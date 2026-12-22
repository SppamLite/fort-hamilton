(ns test.apt-index-test
  (:require [babashka.fs :as fs]
            [babashka.process :as process]
            [clojure.string :as str]
            [clojure.test :refer [deftest is testing]]
            [tasks.apt-index :as index]
            [test.fixtures :as fixtures])
  (:import [java.time Instant ZoneOffset]
           [java.time.format DateTimeFormatter]))

(def now (Instant/parse "2026-12-21T12:00:00Z"))
(def release "Suite: trixie\nDate: Mon, 21 Dec 2026 12:00:00 UTC\n")

(deftest signed-date-and-age
  (is (= "Signed trixie index: 2026-12-21T12:00:00+00:00, age: 7 days, 0:00:00"
         (index/check-date release (.plusSeconds now (* 7 86400)))))
  (is (= (index/check-date release now)
         (index/check-date "dAtE: Mon, 21 Dec 2026 13:00:00 +0100\r\n" now)))
  (is (str/includes? (index/check-date release (.minusSeconds now 300)) "Signed trixie index"))
  (is (thrown-with-msg? Exception #"future" (index/check-date release (.minusSeconds now 301))))
  (is (thrown-with-msg? Exception #"older" (index/check-date release (.plusSeconds now 604801)))))

(deftest missing-duplicate-or-invalid
  (doseq [text ["" (str release release) (str release "DATE: invalid")]]
    (is (thrown-with-msg? Exception #"exactly one" (index/check-date text now)) text))
  (doseq [text ["Date: invalid" "Date: 31 Feb 2026 12:00:00 GMT" "Date: 21 Dec 2026 24:00:00 UTC"]]
    (is (thrown-with-msg? Exception #"invalid signed Date" (index/check-date text now)) text))
  (doseq [zone ["" " -0000"]]
    (is (thrown-with-msg? Exception #"no time zone"
                          (index/check-date (str/replace release " UTC" zone) now)))))

(defn- executable [dir name script]
  (let [file (fs/file dir name)]
    (spit file (str "#!/bin/sh\nset -eu\n" script "\n"))
    (fs/set-posix-file-permissions file "rwx------")))

(defn- project [dir]
  (fixtures/project dir)
  (fs/create-dir (fs/path dir "docs"))
  (spit (fs/file dir "docs/fort-hamilton.sources")
        "URIs: https://example.invalid/deb\nSigned-By:\n BEGIN\n .\n KEY\n END\n")
  (executable dir "gpg"
    "test \"$*\" = \"--no-options --batch --dearmor -o $PWD/cloudsmith.gpg\"
     read -r start; read -r blank; read -r key; read -r end
     test \"$start:$blank:$key:$end\" = 'BEGIN::KEY:END'
     echo keyring > \"$5\"")
  (executable dir "curl"
    "test \"$*\" = '-fsSL --proto =https --max-time 60 -o InRelease https://example.invalid/deb/dists/trixie/InRelease'
     echo \"$ENVELOPE\" > InRelease
     if [ -z \"$ENVELOPE\" ]; then exit 22; fi")
  (executable dir "gpgv"
    "test \"$*\" = \"--keyring $PWD/cloudsmith.gpg --output - InRelease\"
     test -s \"$2\"; test -s InRelease
     echo \"$PLAINTEXT\"
     if [ \"$SIGNATURE\" = bad ]; then echo 'bad signature' >&2; exit 1; fi"))

(defn- monitor [dir envelope plaintext signature]
  (process/shell {:dir dir :out :string :err :string :continue true
                  :extra-env {"PATH" (str dir) "ENVELOPE" envelope
                              "PLAINTEXT" plaintext "SIGNATURE" signature}}
                 (str (fs/which "bb")) "monitor-apt"))

(deftest only-authenticated-output
  (fs/with-temp-dir [dir]
    (project dir)
    (let [fresh (str "Date: " (.format DateTimeFormatter/RFC_1123_DATE_TIME
                                       (.atOffset (Instant/now) ZoneOffset/UTC)))
          stale "Date: Sat, 01 Jan 2000 00:00:00 UTC"]
      (testing "the downloaded envelope is not the release"
        (let [{:keys [exit out err]} (monitor dir stale fresh "good")]
          (is (zero? exit) err)
          (is (str/includes? out "Signed trixie index:"))))
      (testing "a fresh envelope cannot hide stale signed data"
        (let [{:keys [exit err]} (monitor dir fresh stale "good")]
          (is (= 1 exit))
          (is (str/includes? err "older than seven days") err)))
      (testing "a failed download stops verification"
        (let [{:keys [exit out err]} (monitor dir "" fresh "good")]
          (is (= 1 exit))
          (is (str/includes? err "curl exited with status 22") err)
          (is (str/blank? out))))
      (testing "discard even fresh plaintext if verification fails"
        (let [{:keys [exit out err]} (monitor dir fresh fresh "bad")]
          (is (= 1 exit))
          (is (str/includes? err "bad signature") err)
          (is (str/includes? err "APT index check failed: gpgv exited with status 1") err)
          (is (str/blank? out)))))))
