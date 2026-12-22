(ns test.fixtures
  (:require [babashka.fs :as fs]))

(defn project [dir]
  (fs/copy "bb.edn" dir)
  (fs/create-dir (fs/path dir "dev"))
  (fs/copy-tree "dev/tasks" (fs/path dir "dev/tasks")))
