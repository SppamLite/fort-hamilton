(ns test.build-test
  (:require [test.fixtures :as fixtures]
            [babashka.fs :as fs]
            [babashka.process :as process]
            [clojure.string :as str]
            [clojure.test :refer [deftest is]]))

(deftest build-options
  (fs/with-temp-dir [dir]
    (fixtures/project dir)
    (let [go (fs/file dir "fake go")
          opts {:dir (str dir) :extra-env {"GO" (str go) "GOWORK" "invalid"}}]
      (spit go "#!/bin/sh\nprintf '%s\\n' \"$GOWORK\" \"$CGO_ENABLED\" \"$GOOS\" \"$GOARCH\" \"$@\"\n")
      (fs/set-posix-file-permissions go "rwx------")
      (doseq [args [["v1.2.3"] ["--version" "v1" "--version" "v2"] ["--version" "v1" "extra"]]]
        (let [{:keys [exit out]} (apply process/sh opts "bb" "build" args)]
          (is (not (zero? exit)) (str args))
          (is (empty? out))))
      (doseq [[args version] [[[] "development"] [["--version" "v1.2.3"] "v1.2.3"]]]
        (let [{:keys [exit out err]} (apply process/sh opts "bb" "build" args)]
          (is (zero? exit) err)
          (is (= ["off" "0" "linux" "amd64" "build" "-mod=readonly" "-trimpath"
                  "-ldflags" (str "-X main.version=" version) "-o" "fort" "./cmd/fort"]
                 (str/split-lines out))))))))

(deftest clean-only-root-executable
  (fs/with-temp-dir [dir]
    (fixtures/project dir)
    (fs/create-dir (fs/path dir "dist"))
    (spit (fs/file dir "fort") "local")
    (spit (fs/file dir "dist/fort") "release")
    (doseq [arg ["--help" "-h" "extra" "--unknown"]]
      (let [{:keys [exit out]} (process/sh {:dir dir} "bb" "clean" arg)]
        (if (#{"--help" "-h"} arg)
          (do (is (zero? exit)) (is (str/includes? out "Usage: bb clean")))
          (is (not (zero? exit))))
        (is (= "local" (slurp (fs/file dir "fort"))))))
    (dotimes [_ 2]
      (process/shell {:dir (str dir)} "bb" "clean")
      (is (not (fs/exists? (fs/path dir "fort"))))
      (is (= "release" (slurp (fs/file dir "dist/fort")))))))
