(ns tasks.notices
  (:require [babashka.fs :as fs]
            [babashka.process :refer [shell]]
            [cheshire.core :as json]
            [clojure.java.io :as io]
            [clojure.string :as str]))

(def license #"(?i)(?:licen[cs]e|copying)(?:[.-].+)?")
(def notice #"(?i)(?:notice|patents|authors|copyright|third-party-notices|opensourcesoftwarenotice)(?:\.(?:txt|md))?")
(def source-fields [:GoFiles :SFiles :HFiles :EmbedFiles])

(defn- fail [message]
  (throw (ex-info message {:babashka/exit 1})))

(defn- go [env & args]
  (:out (apply shell {:extra-env (assoc env "GOWORK" "off") :out :string}
               (or (System/getenv "GO") "go") args)))

(defn- packages [env]
  (let [fields (str/join "," (map name (concat [:Dir :Module :Standard] source-fields)))
        data (go env "list" "-mod=readonly" "-deps" (str "-json=" fields) "./cmd/fort")]
    ;; go list writes consecutive JSON objects rather than an array.
    (json/parsed-seq (java.io.StringReader. data) true)))

(defn- package-files [root pkg]
  (let [dir (fs/path (:Dir pkg))]
    (when-not (fs/starts-with? dir root)
      (fail (str dir " is outside module root " root)))
    {:dirs (take-while #(and % (fs/starts-with? % root)) (iterate fs/parent dir))
     :sources (for [field source-fields file (field pkg)] (fs/path dir file))}))

(defn- inventory [build env]
  (let [standard {:Path "Go" :Version (:GoVersion build) :Dir (str/trim (go env "env" "GOROOT"))}
        modules (group-by #(if (:Standard %) standard (:Module %)) (packages env))]
    (doseq [{:keys [Path Replace]} (keys modules) :when Replace]
      (fail (str "Cannot verify release licenses for replaced module: " Path)))
    (let [versions (into {} (map (juxt :Path :Version) (keys modules)))]
      (doseq [{:keys [Path Version]} (:Deps build)]
        (when-not (= Version (versions Path))
          (fail (str "License inventory does not match the binary: " Path " " Version)))))
    (for [[module pkgs] (sort-by (comp :Path key) modules) :when (not (:Main module))]
      (let [root (fs/path (:Dir module))]
        {:label (str (:Path module) " " (:Version module)) :root root
         :packages (map #(package-files root %) pkgs)}))))

(defn- read-notice [path]
  ;; A one-byte encoding preserves arbitrary license and embedded file bytes.
  (let [text (String. (fs/read-all-bytes path) "ISO-8859-1")]
    (when (re-find #"(?i)Mozilla Public License|\bMPL-\d" text)
      (fail (str "MPL terms in " path ": review source distribution before packaging")))
    text))

(defn- grants [file]
  (let [text (read-notice file)]
    (when (#{"go" "s" "h"} (fs/extension file))
      ;; Go's math sources use // === to separate grants from algorithm notes.
      (filter #(re-find #"(?i)Permission is hereby granted|Permission to use, copy, modify|Redistribution and use in source" %)
              (re-seq #"(?m)(?:^//(?! ===)[^\n]*\n?)++" text)))))

(defn- ordered [paths]
  ;; Sort by path components, as in the original notice inventory.
  (sort-by #(str/replace (str %) "/" "\u0000") (distinct paths)))

(defn module-notices [{:keys [label root packages]}]
  (let [files (ordered (for [dir (distinct (mapcat :dirs packages))
                             file (fs/list-dir dir)
                             :let [name (fs/file-name file)]
                             :when (and (or (re-matches license name) (re-matches notice name))
                                        (fs/regular-file? file))] file))
        origin #(str label " / " (fs/relativize root %))]
    (when-not (some #(and (= root (fs/parent %)) (re-matches license (fs/file-name %))
                          (pos? (fs/size %))) files)
      (fail (str "Missing license for " label)))
    (concat (for [file files] [(read-notice file) (origin file)])
            (for [file (ordered (mapcat :sources packages)) text (grants file)]
              [text (origin file)]))))

(defn- write-notices [entries]
  (let [groups (group-by first entries)
        file (fs/file "dist/licenses/THIRD-PARTY-NOTICES.txt")]
    (fs/create-dirs "dist/licenses")
    (with-open [out (io/output-stream file)]
      (.write out (.getBytes "Fort Hamilton - third-party notices\n" "UTF-8"))
      (doseq [text (distinct (map first entries))]
        (let [origins (str/join "\n" (map second (groups text)))]
          (.write out (.getBytes (str "\n---\n" origins "\n\n") "UTF-8"))
          (.write out (.getBytes (str text "\n") "ISO-8859-1")))))
    (with-open [out (io/output-stream "dist/licenses/copyright")]
      (io/copy (io/file "LICENSE") out)
      (.write out 10)
      (io/copy file out))))

(defn run
  "Collect notices from the Go toolchain and dependencies of the built executable."
  {:org.babashka/cli {:spec {:binary {:coerce :string :desc "Path to the built Fort executable"}}
                      :require [:binary] :restrict true}}
  [{:keys [binary]}]
  (let [build (json/parse-string (go {} "version" "-m" "-json" binary) true)
        env (select-keys (into {} (map (juxt :Key :Value) (:Settings build)))
                         ["CGO_ENABLED" "GOOS" "GOARCH" "GOAMD64"])]
    (write-notices (mapcat module-notices (inventory build env)))))
