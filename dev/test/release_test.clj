(ns test.release-test
  (:require [babashka.fs :as fs]
            [babashka.process :as process]
            [clojure.string :as str]
            [clojure.test :refer [deftest is testing]]
            [tasks.notices :as notices]
            [tasks.tools :as tools]
            [test.fixtures :as fixtures]))

(defn- executable [path script]
  (spit (fs/file path) (str "#!/bin/sh\nset -eu\n" script))
  (fs/set-posix-file-permissions path "rwx------"))

(deftest release-commands
  (fs/with-temp-dir [dir]
    (fixtures/project dir)
    (let [cache (fs/create-dir (fs/path dir ".tools"))
          tool (fs/path cache (str "goreleaser-" (get-in tools/pins [:goreleaser :version])))
          calls (fs/file dir "calls")
          run (fn [task mode]
                (spit calls "")
                (process/sh {:dir (str dir) :extra-env {"GO" "custom-go" "MODE" mode}} "bb" task))]
      (executable tool "echo \"$GOWORK $GO $*\" >> calls
if [ \"$1\" = check ]; then test \"$MODE\" != invalid; exit; fi
mkdir -p dist
echo package > dist/archive
(cd dist && sha256sum archive > SHA256SUMS)
if [ \"$MODE\" = corrupt ]; then echo changed > dist/archive; fi\n")
      (doseq [[task suffix] [["release-build" ""] ["release-snapshot" " --snapshot"]]]
        (testing task
          (doseq [arg ["--help" "-h" "extra" "--unknown"]]
            (spit calls "")
            (let [{:keys [exit out]} (process/sh {:dir dir} "bb" task arg)]
              (if (#{"--help" "-h"} arg)
                (do (is (zero? exit)) (is (str/includes? out (str "Usage: bb " task))))
                (is (not (zero? exit))))
              (is (empty? (slurp calls)))))
          (let [{:keys [exit err]} (run task "ok")]
            (is (zero? exit) err)
            (is (= ["off custom-go check" (str "off custom-go release --clean --skip=publish" suffix)]
                   (fs/read-all-lines calls))))))
      (is (not (zero? (:exit (run "release-build" "invalid")))))
      (is (= ["off custom-go check"] (fs/read-all-lines calls)))
      (is (not (zero? (:exit (run "release-snapshot" "corrupt"))))))))

(deftest snapshot-version-must-be-unambiguous
  (fs/with-temp-dir [dir]
    (fixtures/project dir)
    (let [{:keys [exit err]} (process/sh {:dir dir} "bb" "check-snapshot" "--binary" "fort"
                                         "--version" "v1" "--version" "v2")]
      (is (not (zero? exit)))
      (is (str/includes? err "--version at most once")))))

(deftest package-verification-only
  (fs/with-temp-dir [dir]
    (fixtures/project dir)
    (let [go (fs/path dir "go")
          opts {:dir (str dir) :extra-env {"GO" (str go)}}]
      (executable go "echo \"$GOWORK $*\"\n")
      (doseq [[args suffix] [[[] ""] [["--tag" "v1.2.3"] " v1.2.3"]]]
        (let [{:keys [exit out err]} (apply process/sh opts "bb" "check-packages" args)]
          (is (zero? exit) err)
          (is (= (str "off run -mod=readonly ./dev/packages" suffix "\n") out))))
      (doseq [args [["--tag" ""] ["v1.2.3"] ["--tag" "v1.2.3" "extra"]
                    ["--tag" "v1" "--tag" "v2"]]]
        (is (not (zero? (:exit (apply process/sh opts "bb" "check-packages" args)))))))))

(deftest notice-safeguards
  (fs/with-temp-dir [root]
    (let [dir (fs/create-dir (fs/path root "nested"))
          source (fs/file dir "code.go")
          module {:label "example v1" :root root :packages [{:dirs [root dir] :sources [source]}]}
          collect #(vec (notices/module-notices module))]
      (spit (fs/file dir "NOTICE.md") "nested notice")
      (spit source "// Permission is hereby granted\n// ===\n// algorithm notes\n")
      (is (thrown-with-msg? Exception #"Missing license" (collect)))
      (spit (fs/file root "LICENSE") "license")
      (is (= [["license" "example v1 / LICENSE"]
              ["nested notice" "example v1 / nested/NOTICE.md"]
              ["// Permission is hereby granted\n" "example v1 / nested/code.go"]]
             (collect)))
      (spit source "// MPL-2.0")
      (is (thrown-with-msg? Exception #"MPL terms" (collect))))))
