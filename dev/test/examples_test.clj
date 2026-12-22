(ns test.examples-test
  (:require [babashka.fs :as fs]
            [babashka.process :as process]
            [clojure.string :as str]
            [clojure.test :refer [deftest is testing]]
            [test.fixtures :as fixtures]))

(defn- executable [dir name text]
  (let [file (fs/file dir name)]
    (spit file text)
    (fs/set-posix-file-permissions file "rwx------")))

(defn- project [dir]
  (fixtures/project dir)
  (executable dir "go"
    "#!/bin/sh
set -eu
test \"$GOWORK\" = off
echo \"$1\" >> calls
case $1 in
  build) echo development > fort; /bin/chmod +x fort ;;
  test)
    if [ \"${FORT_TEST_COMPOSE_ARGV:-}\" = 1 ]; then
      echo \"$*\"
      exit 0
    fi
    test \"$CGO_ENABLED:$GOOS:$GOARCH\" = 0:linux:amd64
    test \"$*\" = \"test -mod=readonly -trimpath -c -o $6 ./examples/podman-secrets-smoke\"
    echo fixtures > \"$6\" ;;
  *) exit 1 ;;
esac\n")
  (executable dir "python3"
    "#!/bin/sh
set -eu
test -x fort
case $1 in */fort-up.py) test \"$GOWORK\" = off ;; esac
echo \"$*\" >> calls\n")
  (fs/create-sym-link (fs/path dir "sha256sum") (fs/which "sha256sum"))
  (fs/create-dirs (fs/path dir "examples/podman-secrets-smoke"))
  (doseq [file ["fort-up.py" "offline.py"]]
    (fs/copy (fs/path "examples/podman-secrets-smoke" file)
             (fs/path dir "examples/podman-secrets-smoke"))))

(defn- run [dir & args]
  (let [calls (fs/file dir "calls")]
    (spit calls "")
    (assoc (apply process/sh {:dir dir :env {"PATH" (str dir) "GOWORK" "invalid" "GO" (str (fs/path dir "go"))}}
                  (str (fs/which "bb")) args)
           :calls (fs/read-all-lines calls))))

(deftest smoke-commands
  (fs/with-temp-dir [dir]
    (project dir)
    (doseq [[task driver] [["test-offline" "offline.py"] ["test-fort-up" "fort-up.py"]]]
      (let [{:keys [exit err calls]} (run dir task)]
        (is (zero? exit) err)
        (is (= ["build" (str "examples/podman-secrets-smoke/" driver)] calls))))
    (let [{:keys [exit err out]} (run dir "test-compose-argv")]
      (is (zero? exit) err)
      (is (= "test -mod=readonly -count=1 -v -run ^TestComposeProviderArgv$ ./internal/project\n" out)))))

(defn- check-kit [dir name expected]
  (let [kit (fs/path dir name)
        result (process/sh {:dir kit :extra-env {"LC_ALL" "C"}} "sha256sum" "--strict" "-c" "SHA256SUMS")]
    (is (zero? (:exit result)) (:err result))
    (is (= ["fort: OK" "fixtures.test: OK" "fort-up.py: OK" "offline.py: OK"]
           (str/split-lines (:out result))))
    (is (= "rwx------" (fs/posix->str (fs/posix-file-permissions kit))))
    (is (fs/executable? (fs/path kit "fort")))
    (is (not (fs/sym-link? (fs/path kit "fort"))))
    (is (= expected (slurp (fs/file kit "fort"))))))

(deftest debian-kits
  (fs/with-temp-dir [dir]
    (project dir)
    (testing "default development build"
      (let [{:keys [exit err calls]} (run dir "debian-acceptance")]
        (is (zero? exit) err)
        (is (= ["build" "test"] calls))
        (check-kit dir ".tools/debian13-acceptance" "development\n")))
    (testing "copy the exact supplied executable, not the existing development build"
      (executable dir "approved" "approved bytes")
      (fs/create-sym-link (fs/path dir "release binary") (fs/path dir "approved"))
      (let [{:keys [exit err calls]} (run dir "debian-acceptance" "--kit" "new kit" "--binary" "release binary")]
        (is (zero? exit) err)
        (is (= ["test"] calls))
        (check-kit dir "new kit" "approved bytes")))
    (testing "never overwrite an existing kit or silently fall back to a build"
      (doseq [args [["--kit" "new kit"] ["--kit" ""] ["--binary" ""] ["--binary" "missing"]
                    ["--binary" "calls"] ["unexpected"]]]
        (let [{:keys [exit calls]} (apply run dir "debian-acceptance" args)]
          (is (not (zero? exit)) (str args))
          (is (empty? calls))))
      (check-kit dir "new kit" "approved bytes"))
    (testing "remove only the incomplete kit when fixture compilation fails"
      (executable dir "go" "#!/bin/sh\nexit 7\n")
      (let [result (run dir "debian-acceptance" "--kit" "incomplete" "--binary" "approved")]
        (is (not (zero? (:exit result))))
        (is (not (fs/exists? (fs/path dir "incomplete"))))
        (is (= "approved bytes" (slurp (fs/file dir "approved"))))))
    (let [{:keys [exit out calls]} (run dir "debian-acceptance" "--help")]
      (is (zero? exit))
      (is (empty? calls))
      (is (str/includes? out "--kit"))
      (is (str/includes? out "--binary")))))
