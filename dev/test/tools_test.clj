(ns test.tools-test
  (:require [babashka.fs :as fs]
            [babashka.process :refer [shell]]
            [clojure.test :refer [deftest is testing]]
            [tasks.tools :as tools]))

(def fixture {:repo "local/tool" :version "v1" :asset "tool-%s"
              :sha256 "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"})

(deftest raw-and-cached
  (fs/with-temp-dir [cache]
    (with-redefs [tools/download (fn [url file]
                                  (is (= "https://github.com/local/tool/releases/download/v1/tool-v1" url))
                                  (spit file "abc"))]
      (let [path (tools/install cache :tool fixture)]
        (is (= (str (fs/path cache "tool-v1")) path))
        (is (= "abc" (slurp path)))
        (is (fs/executable? path))
        (with-redefs [tools/download (fn [& _] (throw (Exception. "unexpected download")))]
          (is (= path (tools/install cache :tool fixture))))
        (is (= [(fs/path path)] (fs/list-dir cache)))))))

(deftest nested-archive
  (fs/with-temp-dir [dir]
    (fs/create-dir (fs/path dir "tool-v1"))
    (spit (fs/file dir "tool-v1/tool") "binary")
    (shell {:dir (str dir)} "tar" "-czf" "archive.tar.gz" "tool-v1/tool")
    (let [archive (fs/path dir "archive.tar.gz")
          digest (subs (:out (shell {:out :string} "sha256sum" (str archive))) 0 64)
          pin (assoc fixture :member "tool-%s/tool" :sha256 digest)]
      (with-redefs [tools/download (fn [_ file] (fs/copy archive file))]
        (let [path (tools/install (fs/path dir "cache") :tool pin)]
          (is (= "binary" (slurp path)))
          (is (fs/executable? path)))))))

(deftest failed-installs-leave-no-files
  (fs/with-temp-dir [cache]
    (testing "interrupted download"
      (with-redefs [tools/download (fn [_ file] (spit file "partial") (throw (Exception. "offline")))]
        (is (thrown-with-msg? Exception #"offline" (tools/install cache :tool fixture)))
        (is (empty? (fs/list-dir cache)))))
    (testing "reject corrupt archive before running tar"
      (with-redefs [tools/download (fn [_ file] (spit file "corrupt"))]
        (is (thrown-with-msg? Exception #"SHA-256 verification failed"
                              (tools/install cache :tool (assoc fixture :member "tool"))))
        (is (empty? (fs/list-dir cache)))))))
