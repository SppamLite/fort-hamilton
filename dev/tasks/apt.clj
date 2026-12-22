(ns tasks.apt
  (:require [babashka.fs :as fs]
            [babashka.process :refer [shell]]
            [clojure.data.json :as json]
            [clojure.string :as str])
  (:import [java.security MessageDigest]
           [java.time Instant OffsetDateTime]
           [java.util Arrays]))

(def ^:private repo "SppamLite/fort-hamilton")
(def ^:private destination "sppamlitte/fort-hamilton/debian/trixie")

(defn- fail [message]
  (throw (ex-info message {:babashka/exit 1})))

(defn package-name [tag channel replacement]
  (when-not (= "stable" channel)
    (fail "Cloudsmith has one stable repository. Omit CHANNEL or set it to stable."))
  (when-not (re-matches #"v[0-9]+\.[0-9]+\.[0-9]+" tag)
    (fail "Use --version vX.Y.Z. Release candidates stay on GitHub."))
  (when (seq replacement)
    (fail "Do not set APT_DEB. Verification downloads the published package."))
  (str "fort-hamilton_" (subs tag 1) "_amd64.deb"))

(defn- read-file [path]
  (when-not (and (fs/regular-file? path {:nofollow-links true}) (pos? (fs/size path)))
    (fail (str "Expected a nonempty regular file: " path)))
  (fs/read-all-bytes path))

(defn- digest [path]
  (let [hash (.digest (MessageDigest/getInstance "SHA-256") (read-file path))]
    (format "%064x" (BigInteger. 1 hash))))

(defn check-manifest [text asset hash]
  ;; Count malformed entries too. Never open a path from the manifest.
  (let [names #{asset (str "*" asset)}
        entries (filter #(names (second (re-seq #"(?U)\S+" %))) (str/split text #"\n"))]
    (when-not (= [(str hash "  " asset)] entries)
      (fail (str "Expected the exact checksum for " asset " once in dist/SHA256SUMS.")))))

(defn- original [asset]
  (let [path (str "dist/" asset)
        hash (digest path)
        sums (read-file "dist/SHA256SUMS")]
    (check-manifest (String. sums "UTF-8") asset hash)
    {:path path :hash hash :sums sums}))

(defn- recheck [{:keys [path hash sums]}]
  (when-not (Arrays/equals sums (read-file "dist/SHA256SUMS"))
    (fail "The local SHA256SUMS changed during verification."))
  (when-not (= hash (digest path))
    (fail (str "The local package changed during verification: " path))))

(defn- published? [date]
  (try
    (and (string? date)
         (re-matches #"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)" date)
         (not= (Instant/parse "0001-01-01T00:00:00Z") (.toInstant (OffsetDateTime/parse date))))
    (catch java.time.format.DateTimeParseException _ false)))

(defn check-release [release tag asset]
  (when-not (and (= tag (:tag_name release)) (published? (:published_at release))
                 (true? (:immutable release)) (false? (:draft release)) (false? (:prerelease release)))
    (fail (str "Expected an immutable release published as " tag ", not a draft or prerelease.")))
  (let [names (map :name (:assets release))]
    (when-not (every? #(and (string? %) (seq %)) names)
      (fail "Missing GitHub asset name."))
    (when-not (= {asset 1 "SHA256SUMS" 1}
                 (frequencies (filter #(or (= "SHA256SUMS" %) (str/ends-with? % ".deb")) names)))
      (fail (str "Expected exactly one " asset ", no other .deb and one SHA256SUMS on GitHub.")))))

(defn- command [output program action & args]
  (let [{:keys [exit out]} (try
                             (apply shell {:out output :continue true} program action args)
                             (catch java.io.IOException e (fail (ex-message e))))]
    (when-not (zero? exit)
      (fail (str program " " action " failed with exit status " exit ".")))
    out))

(defn- github [endpoint]
  (let [data (command :string "gh" "api" (str "repos/" repo "/" endpoint))]
    (try
      (json/read-str (str/trimr data) :key-fn keyword :extra-data-fn json/on-extra-throw)
      (catch Exception _ (fail (str "Invalid GitHub metadata for " endpoint))))))

(defn- verify-tag [tag asset]
  (let [ref (str "refs/tags/" tag)
        result (command :string "git" "rev-parse" "--quiet" "--verify" (str ref "^{commit}"))
        commit (str/replace result #"\n\z" "")]
    (when-not (re-matches #"[0-9a-f]{40}" commit)
      (fail (str "Invalid local commit for " tag)))
    (check-release (github (str "releases/tags/" tag)) tag asset)
    (when-not (= commit (:sha (github (str "commits/" ref))))
      (fail (str "GitHub tag does not match local commit " commit)))
    commit))

(defn- compare-package [source path expected]
  (let [actual (digest path)]
    (println source (str "SHA256: " actual))
    (when-not (= expected actual)
      (fail (str source " package SHA256 mismatch: expected " expected ", got " actual)))))

(defn- keep-failure [dir deb log error]
  (let [message (ex-message error)
        actual (try (digest deb) (catch Exception _ nil))]
    (try
      (let [file (fs/create-file (fs/path dir "integrity.log") {:posix-file-permissions "rw-------"})]
        (spit (fs/file file) (str log "Failed: " message "\n"
                                  (when actual (str "GitHub SHA256 on cleanup: " actual "\n")))))
      (catch java.io.IOException e
        (binding [*out* *err*] (println "Cannot save integrity.log:" (ex-message e)))))
    (fail (str "Treat files in " dir " as untrusted: " message))))

(defn- compare-downloads [tag asset commit {:keys [hash sums] :as build} third]
  (let [dir (fs/create-temp-dir {:dir (or (System/getenv "TMPDIR") (fs/temp-dir)) :prefix "fort-apt."})
        deb (fs/path dir asset)
        log (java.io.StringWriter.)]
    (try
      (binding [*out* log]
        (println tag commit "stable")
        (println (str "Local: " hash "  " asset))
        (command :inherit "gh" "release" "download" tag "--repo" repo "--dir" (str dir)
                 "--pattern" asset "--pattern" "SHA256SUMS")
        (when-not (Arrays/equals sums (read-file (fs/path dir "SHA256SUMS")))
          (fail "GitHub and local SHA256SUMS differ."))
        (compare-package "GitHub" deb hash)
        (when third (compare-package "Cloudsmith" third hash))
        (recheck build))
      (catch Exception e (keep-failure dir deb log e)))
    (fs/delete-tree dir)
    (print (str log))))

(defn- verified-build [tag third]
  (let [asset (package-name tag (or (System/getenv "CHANNEL") "stable") (System/getenv "APT_DEB"))
        build (try (original asset)
                   (catch Exception e
                     (fail (str "Use the original build. Do not rebuild for promotion. " (ex-message e)))))
        commit (verify-tag tag asset)]
    (compare-downloads tag asset commit build third)
    build))

(defn- version [opts]
  (when (or (not= 1 (count (:version opts))) (seq (get-in (meta opts) [:org.babashka/cli :args])))
    (fail "Specify --version TAG once and omit positional arguments."))
  (first (:version opts)))

(defn verify
  "Compare the original package with GitHub without running Cloudsmith."
  {:org.babashka/cli {:spec {:version {:coerce [:string] :desc "Final release tag (vX.Y.Z)"}
                             :cloudsmith-deb {:coerce :string :desc "Path to a separate Cloudsmith download"}}
                      :require [:version] :restrict true}}
  [{:keys [cloudsmith-deb] :as opts}]
  (when (and cloudsmith-deb (str/blank? cloudsmith-deb))
    (fail "Specify a path with --cloudsmith-deb PATH."))
  (verified-build (version opts) cloudsmith-deb)
  nil)

(defn promote
  "Preview the upload unless --confirm matches the final tag."
  {:org.babashka/cli {:spec {:version {:coerce [:string] :desc "Final release tag (vX.Y.Z)"}
                             :confirm {:coerce [:string] :desc "Repeat the exact tag once to publish locally"}}
                      :require [:version] :restrict true}}
  [{:keys [confirm] :as opts}]
  (let [tag (version opts)]
    (when confirm
      (when-not (= [tag] confirm)
        (fail "Specify --confirm once. It must exactly match --version to publish."))
      (when (some #(seq (System/getenv %)) ["CI" "GITHUB_ACTIONS"])
        (fail "Publication to Cloudsmith is local only, not available in CI.")))
    (let [{:keys [path] :as build} (verified-build tag nil)
          cli (or (not-empty (System/getenv "CLOUDSMITH")) "cloudsmith")]
      (command :inherit cli "whoami")
      (println (str "Cloudsmith: " path " -> " destination " (main)"))
      (recheck build)
      (apply command :inherit cli "push" "deb"
             (concat (when-not confirm ["--dry-run"])
                     ["--component" "main" "--no-republish" destination path]))
      (if confirm
        (println "Check the APT candidate and compare the downloaded package with the local build. See docs/releases.md.")
        (println "Dry run only. After review: bb promote-apt --version" tag "--confirm" tag)))))
(ns tasks.apt)