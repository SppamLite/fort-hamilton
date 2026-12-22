(ns test.test-dev-test
  (:require [test.fixtures :as fixtures]
            [babashka.fs :as fs]
            [babashka.process :as process]
            [clojure.string :as str]
            [clojure.test :refer [deftest is testing]]))

(deftest test-dev-exit-status
  (fs/with-temp-dir [dir]
    (fixtures/project dir)
    (fs/create-dirs (fs/path dir "dev/test"))
    (doseq [[body status summary] [["(is true)" 0 "0 failures, 0 errors"]
                                   ["(is false)" 1 "1 failures, 0 errors"]
                                   ["(throw (ex-info \"oops\" {}))" 1 "0 failures, 1 errors"]]]
      (testing body
        (spit (fs/file dir "dev/test/sample_test.clj")
              (str "(ns test.sample-test (:require [clojure.test :refer [deftest is]]))\n"
                   "(deftest sample " body ")"))
        (let [{:keys [exit out err]} (process/sh {:dir (str dir)} "bb" "test-dev")]
          (is (= status exit) err)
          (is (str/includes? out summary) (str out err)))))))
