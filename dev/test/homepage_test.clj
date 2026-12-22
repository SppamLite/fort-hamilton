(ns test.homepage-test
  (:require [babashka.fs :as fs]
            [babashka.process :as process]
            [clojure.test :refer [deftest is testing]]
            [tasks.homepage :as homepage]
            [test.fixtures :as fixtures]))

(def pin "SHA256:a83f5d50952055fc47f2aef4caa71d4e4cc73a890618614a6f1a6e0d1e8043e5")

(defn fixture [dir]
  (let [docs (fs/create-dir (fs/path dir "docs"))]
    (doseq [[name text] {"fort-hamilton.sources" "Types: deb\nSuites: trixie\n"
                         "install.sh" (str "#!/bin/sh\npin=" pin "\nexit 42\n")
                         "debian-install.md" (str "download " pin " &&\n")
                         "index.html" (str "<code>" pin "</code>\n")
                         "fort.css" "body {}\n"
                         "private.txt" "not for publication"}]
      (spit (fs/file docs name) text))
    (fs/write-bytes (fs/path docs "fort-editor.png") (byte-array [-119 80 78 71 0 -1]))
    [docs (fs/path dir "new site")]))

(defn mode [path] (fs/posix->str (fs/posix-file-permissions path)))

(deftest exact-site
  (fs/with-temp-dir [dir]
    (let [[docs site] (fixture dir)
          names #{"fort-editor.png" "fort-hamilton.sources" "fort.css" "index.html" "install.sh"}]
      (homepage/stage docs site)
      (is (= "rwxr-xr-x" (mode site)))
      (is (= names (set (map fs/file-name (fs/list-dir site)))))
      (doseq [name names]
        (is (= "rw-r--r--" (mode (fs/path site name))))
        (is (= (seq (fs/read-all-bytes (fs/path docs name)))
               (seq (fs/read-all-bytes (fs/path site name)))))))))

(deftest invalid-inputs
  (doseq [[name text reason] [["fort.css" "" #"nonempty"]
                              ["fort-hamilton.sources" "changed" #"SHA-256"]
                              ["debian-install.md" "wrong" #"debian-install.md"]
                              ["index.html" "wrong" #"index.html"]
                              ["install.sh" "exit 0" #"SHA-256"]
                              ["install.sh" (str "#pin=" pin) #"SHA-256"]
                              ["install.sh" (str "pin=" pin "0") #"SHA-256"]
                              ["install.sh" (str "pin=" pin "\nif true; then\n") #"syntax"]]]
    (testing name
      (fs/with-temp-dir [dir]
        (let [[docs site] (fixture dir)]
          (spit (fs/file docs name) text)
          (is (thrown-with-msg? Exception reason (homepage/stage docs site)))
          (is (not (fs/exists? site))))))))

(deftest reject-links-and-nonfiles
  (doseq [name [nil "install.sh" "fort-hamilton.sources" "debian-install.md" "fort-editor.png"]]
    (fs/with-temp-dir [dir]
      (let [[docs site] (fixture dir)
            path (if name (fs/path docs name) docs)
            real (fs/move path (fs/path dir "real"))]
        (fs/create-sym-link path real)
        (is (thrown-with-msg? Exception (re-pattern (fs/file-name path)) (homepage/stage docs site)))
        (is (not (fs/exists? site))))))
  (fs/with-temp-dir [dir]
    (let [[docs site] (fixture dir)
          path (fs/path docs "fort.css")]
      (doseq [change [fs/delete fs/create-dir]]
        (change path)
        (is (thrown-with-msg? Exception #"fort.css" (homepage/stage docs site)))
        (is (not (fs/exists? site)))))))

(deftest require-new-output
  (fs/with-temp-dir [dir]
    (let [[docs site] (fixture dir)]
      (is (thrown? java.nio.file.NoSuchFileException (homepage/stage docs (fs/path site "child"))))
      (fs/create-sym-link site docs)
      (doseq [existing [docs (fs/path docs "private.txt") site]]
        (is (thrown? java.nio.file.FileAlreadyExistsException (homepage/stage docs existing))))
      (is (= "not for publication" (slurp (fs/file site "private.txt")))))))

(deftest clean-partial-output
  (fs/with-temp-dir [dir]
    (let [[docs site] (fixture dir)]
      (with-redefs [fs/set-posix-file-permissions (fn [& _] (throw (Exception. "chmod failed")))]
        (is (thrown-with-msg? Exception #"chmod failed" (homepage/stage docs site))))
      (is (not (fs/exists? site))))))

(deftest require-site-option
  (fs/with-temp-dir [dir]
    (fixtures/project dir)
    (let [[_ site] (fixture dir)]
      (doseq [args [[] ["--site" ""] ["--site" (str site) "extra"]]]
        (is (not (zero? (:exit (apply process/sh {:dir (str dir)} "bb" "stage-homepage" args)))))
        (is (not (fs/exists? site)))))))
