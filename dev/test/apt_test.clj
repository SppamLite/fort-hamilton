(ns test.apt-test
  (:require [babashka.fs :as fs]
            [babashka.process :as process]
            [clojure.data.json :as json]
            [clojure.string :as str]
            [clojure.test :refer [deftest is testing]]
            [tasks.apt :as apt]
            [test.fixtures :as fixtures]))

(def tag "v1.2.3")
(def asset "fort-hamilton_1.2.3_amd64.deb")
(def commit "0123456789abcdef0123456789abcdef01234567")
(def hash-value "46a64643571648441e834f80b87001dfc453f97fe2fafc1a799f4b9aea956940")
(def line (str hash-value "  " asset "\n"))
(def release {:tag_name tag :published_at "2026-01-01T00:00:00Z"
              :immutable true :draft false :prerelease false
              :assets [{:name asset} {:name "SHA256SUMS"} {:name "other.rpm"}]})

(deftest stable-packages
  (is (= asset (apt/package-name tag "stable" nil)))
  (doseq [version ["" "1.2.3" "v1.2" "v1.2.3-rc.1" "v1.2.3+build" "v1.2.3\n" "v1.2.3/other"]]
    (is (thrown? Exception (apt/package-name version "stable" nil))))
  (doseq [channel ["" "testing" "other"]]
    (is (thrown? Exception (apt/package-name tag channel nil))))
  (is (thrown? Exception (apt/package-name tag "stable" "replacement.deb"))))

(deftest immutable-release
  (is (nil? (apt/check-release release tag asset)))
  (doseq [field (keys release)]
    (is (thrown? Exception (apt/check-release (dissoc release field) tag asset)) (str field))
    (is (thrown? Exception (apt/check-release (assoc release field nil) tag asset)) (str field)))
  (doseq [change [{:tag_name "v1.2.4"} {:immutable false} {:draft true} {:prerelease true}
                  {:draft "false"} {:published_at "not a date"} {:published_at "0001-01-01T00:00:00Z"}]]
    (is (thrown? Exception (apt/check-release (merge release change) tag asset)) (str change)))
  (doseq [[index name] [[0 "other.zip"] [0 "other.deb"] [1 "checksums"] [2 nil]
                        [2 ""] [2 asset] [2 "other.deb"] [2 "SHA256SUMS"]]]
    (let [changed (assoc-in release [:assets index] (if name {:name name} {}))]
      (is (thrown? Exception (apt/check-release changed tag asset)) (str changed)))))

(deftest exact-manifest-entry
  (is (nil? (apt/check-manifest (str hash-value "  other.rpm\n" line) asset hash-value)))
  (doseq [text ["" (str line line) (str line "wrong  " asset) (str "wrong  " asset)
                (str hash-value " " asset) (str hash-value "  ../" asset)
                (str hash-value "  " asset " extra") (str line hash-value " *" asset)
                (str (str/upper-case hash-value) "  " asset) (str hash-value "  " asset "\r\n")]]
    (is (thrown? Exception (apt/check-manifest text asset hash-value)) text)))

(defn- executable [dir name script]
  (let [file (fs/file dir name)]
    (spit file (str "#!/bin/sh\nset -eu\n" script "\n"))
    (fs/set-posix-file-permissions file "rwx------")))

(defn- project [dir]
  (fixtures/project dir)
  (doseq [name ["dist" "github" "tmp" "bin"]] (fs/create-dir (fs/path dir name)))
  (executable dir "bin/git"
    "test \"$*\" = 'rev-parse --quiet --verify refs/tags/v1.2.3^{commit}'
     test \"$MODE\" != git
     echo \"$LOCAL\"")
  (executable dir "bin/gh"
    "case \"$1 $2\" in
       'api repos/SppamLite/fort-hamilton/releases/tags/v1.2.3')
         test \"$MODE\" != api
         echo \"$RELEASE\" ;;
       'api repos/SppamLite/fort-hamilton/commits/refs/tags/v1.2.3') echo \"$REMOTE\" ;;
       'release download')
         test \"$*\" = \"release download v1.2.3 --repo SppamLite/fort-hamilton --dir $7 --pattern $ASSET --pattern SHA256SUMS\"
         test \"$MODE\" != download
         /bin/cp \"github/$ASSET\" github/SHA256SUMS \"$7/\"
         if [ \"$MODE\" = download-deb ]; then echo changed >> \"dist/$ASSET\"; fi
         if [ \"$MODE\" = download-sums ]; then echo changed >> dist/SHA256SUMS; fi ;;
       *) exit 1 ;;
     esac")
  (executable dir "bin/cloudsmith"
    "printf '%s\\n' \"$@\" >> calls
     test \"$MODE\" != \"$1\"
     if [ \"$1\" = whoami ]; then
       if [ \"$MODE\" = auth-deb ]; then echo changed >> \"dist/$ASSET\"; fi
       if [ \"$MODE\" = auth-sums ]; then echo changed >> dist/SHA256SUMS; fi
     fi"))

(defn- fixture [dir]
  (doseq [folder ["dist" "github"]]
    (spit (fs/file dir folder asset) "local package\n")
    (spit (fs/file dir folder "SHA256SUMS") line))
  (spit (fs/file dir "third copy.deb") "local package\n"))

(defn- run [dir args env]
  ;; No inherited credentials or fallback to installed Git, gh or Cloudsmith.
  (let [calls (fs/file dir "calls")
        defaults {"PATH" (str (fs/path dir "bin")) "TMPDIR" (str (fs/path dir "tmp"))
                  "ASSET" asset "LOCAL" commit "REMOTE" (json/write-str {:sha commit})
                  "RELEASE" (json/write-str release) "MODE" ""}]
    (spit calls "")
    (assoc (apply process/sh {:dir (str dir) :env (merge defaults env)} (str (fs/which "bb")) args)
           :calls (fs/read-all-lines calls))))

(def verify ["verify-apt" "--version" tag])
(def third (into verify ["--cloudsmith-deb" "third copy.deb"]))
(def preview ["promote-apt" "--version" tag])
(def publish (into preview ["--confirm" tag]))

(defn- rejected [dir args env message]
  (let [{:keys [exit calls err out]} (run dir args env)]
    (is (not (zero? exit)) (str args out))
    (is (empty? calls) (str calls))
    (is (and (seq err) (str/includes? err message)) err)))

(deftest command-options
  (fs/with-temp-dir [dir]
    (project dir)
    (fixture dir)
    (doseq [[task option] [["verify-apt" "--cloudsmith-deb"] ["promote-apt" "--confirm"]]]
      (let [{:keys [exit out err]} (run dir [task "--help"] {})]
        (is (zero? exit) err)
        (is (str/includes? out "--version"))
        (is (str/includes? out option)))
      (rejected dir [task] {"VERSION" tag} "version"))
    (doseq [args [(conj verify "extra") (conj third "extra") (conj publish "extra")
                  (conj verify "--cloudsmith-deb" "") (conj preview "--publish" tag)
                  (conj preview "--confirm") (conj preview "--confirm" "")
                  (conj preview "--confirm" "v1.2.4") (conj publish "--confirm" tag)
                  (conj publish "--version" tag) (conj publish "--confirm=")]]
      (testing (str args) (rejected dir args {} "")))
    (doseq [key ["CI" "GITHUB_ACTIONS"]]
      (rejected dir publish {key "true"} "not available in CI"))))

(deftest verification
  (fs/with-temp-dir [dir]
    (project dir)
    (fixture dir)
    (doseq [[args env] [[verify {}] [third {}] [third {"CHANNEL" "stable"}]]]
      (let [{:keys [exit out err calls]} (run dir args env)]
        (is (zero? exit) err)
        (is (empty? calls))
        (is (= (str tag " " commit " stable\nLocal: " line "GitHub SHA256: " hash-value "\n"
                    (when (= args third) (str "Cloudsmith SHA256: " hash-value "\n"))) out))))
    (is (empty? (fs/list-dir (fs/path dir "tmp"))))
    (rejected dir third {"APT_DEB" "third copy.deb"} "Do not set APT_DEB")
    (rejected dir third {"CHANNEL" "testing"} "one stable repository")
    (doseq [task ["verify-apt" "promote-apt"]]
      (let [rc [task "--version" "v1.2.3-rc.1"]]
        (rejected dir rc {} "Release candidates stay on GitHub")
        (rejected dir rc {"CHANNEL" "testing"} "one stable repository")))
    (doseq [metadata [(dissoc release :draft) (assoc release :tag_name "v1.2.4")
                      (assoc release :prerelease true)]]
      (rejected dir publish {"RELEASE" (json/write-str metadata)} "immutable release"))
    (doseq [remote [{} {:sha nil} {:sha "wrong"} {:sha (apply str (repeat 40 "c"))}]]
      (rejected dir third {"REMOTE" (json/write-str remote)} "does not match local commit"))
    (rejected dir third {"LOCAL" "" "REMOTE" "{}"} "Invalid local commit")
    (doseq [key ["RELEASE" "REMOTE"]]
      (rejected dir third {key "{"} "Invalid GitHub metadata"))
    (spit (fs/file dir "third copy.deb") "changed")
    (rejected dir third {} "Cloudsmith package SHA256 mismatch")
    (let [[log] (fs/glob dir "tmp/fort-apt.*/integrity.log")]
      (is (str/includes? (slurp (fs/file log)) "Cloudsmith SHA256:")))
    (doseq [[path content message] [[(str "github/" asset) "changed" "GitHub package SHA256 mismatch"]
                                    ["github/SHA256SUMS" "changed" "GitHub and local SHA256SUMS differ"]
                                    [(str "dist/" asset) "changed" "exact checksum"]
                                    ["dist/SHA256SUMS" (str line line) "exact checksum"]]]
      (fixture dir)
      (spit (fs/file dir path) content)
      (rejected dir publish {} message))
    (fs/delete (fs/path dir "dist/SHA256SUMS"))
    (rejected dir verify {} "original build")))

(def push-args ["--component" "main" "--no-republish" "sppamlitte/fort-hamilton/debian/trixie"
                (str "dist/" asset)])
(def upload (into ["whoami" "push" "deb"] push-args))
(def dry-run (into ["whoami" "push" "deb" "--dry-run"] push-args))

(deftest promotion
  (fs/with-temp-dir [dir]
    (project dir)
    (fixture dir)
    (doseq [[args env expected] [[preview {} dry-run] [preview {"CONFIRM" tag} dry-run]
                                 [preview {"CI" "true"} dry-run]
                                 [publish {"CLOUDSMITH" (str (fs/path dir "bin/cloudsmith"))} upload]]]
      (let [{:keys [exit err calls]} (run dir args env)]
        (is (zero? exit) err)
        (is (= expected calls))))
    (doseq [[mode expected message] [["git" [] "git rev-parse failed"]
                                    ["api" [] "gh api failed"]
                                    ["download" [] "gh release failed"]
                                    ["download-deb" [] "local package changed"]
                                    ["download-sums" [] "local SHA256SUMS changed"]
                                    ["whoami" ["whoami"] "whoami failed"]
                                    ["auth-sums" ["whoami"] "local SHA256SUMS changed"]
                                    ["auth-deb" ["whoami"] "local package changed"]
                                    ["push" upload "push failed"]]]
      (testing mode
        (fixture dir)
        (let [{:keys [exit calls err]} (run dir publish {"MODE" mode})]
          (is (not (zero? exit)))
          (is (str/includes? err message) err)
          (is (= expected calls) err))))))
