(ns tasks.test-dev
  (:require [babashka.fs :as fs]
            [clojure.string :as str]
            [clojure.test :as test]))

(defn- test-namespace [path]
  (-> (fs/relativize "dev" path)
      fs/strip-ext
      (str/replace fs/file-separator ".")
      (str/replace "_" "-")
      symbol))

(defn run
  "Run the tests for Fort maintenance tasks."
  [_]
  (let [namespaces (mapv test-namespace (sort (fs/glob "dev/test" "**_test.clj")))]
    (when (empty? namespaces)
      (throw (ex-info "No tests found in dev/test." {:babashka/exit 1})))
    (doseq [n namespaces] (require n))
    (when-not (test/successful? (apply test/run-tests namespaces))
      (throw (ex-info "Maintenance tests failed." {:babashka/exit 1})))))
