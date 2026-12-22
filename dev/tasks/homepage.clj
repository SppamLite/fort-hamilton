(ns tasks.homepage
  (:require [babashka.fs :as fs]
            [babashka.process :as process]
            [clojure.string :as str])
  (:import [java.io ByteArrayInputStream]
           [java.nio.file Files OpenOption StandardOpenOption]
           [java.security MessageDigest]))

(def public-files ["index.html" "fort.css" "fort-editor.png" "install.sh" "fort-hamilton.sources"])

(defn- fail [message]
  (throw (ex-info message {:babashka/exit 1})))

(defn- read-input [docs name]
  (let [path (fs/path docs name)]
    (when-not (and (fs/regular-file? path {:nofollow-links true}) (pos? (fs/size path)))
      (fail (str "Expected a nonempty regular file: " path)))
    (fs/read-all-bytes path)))

(defn- validate [files]
  (let [installer (files "install.sh")
        {:keys [exit err]} (process/sh {:in (ByteArrayInputStream. installer)} "sh" "-n")
        digest (.digest (MessageDigest/getInstance "SHA-256") (files "fort-hamilton.sources"))
        pin (format "SHA256:%064x" (java.math.BigInteger. 1 digest))]
    (when-not (zero? exit)
      (fail (str "install.sh syntax: " (str/trim err))))
    (doseq [name ["debian-install.md" "index.html" "install.sh"]]
      (let [text (String. (files name) "UTF-8")]
        (when-not (if (= name "install.sh")
                    (some #{(str "pin=" pin)} (str/split text #"\n"))
                    (str/includes? text pin))
          (fail (str "Missing or incorrect fort-hamilton.sources SHA-256 pin in " name)))))))

(defn stage [docs site]
  (when-not (fs/directory? docs {:nofollow-links true})
    (fail (str "Expected a directory, not a file or symlink: " docs)))
  ;; Publish only the bytes we validated, not a second read from the checkout.
  (let [files (into {} (for [name (conj public-files "debian-install.md")]
                         [name (read-input docs name)]))]
    (validate files)
    (fs/create-dir site {:posix-file-permissions "rwx------"})
    (try
      (doseq [name public-files]
        (let [path (fs/path site name)]
          (Files/write path (files name) (into-array OpenOption [StandardOpenOption/CREATE_NEW]))
          (fs/set-posix-file-permissions path "rw-r--r--")))
      (fs/set-posix-file-permissions site "rwxr-xr-x")
      (catch Exception e
        (fs/delete-tree site)
        (throw e)))))

(defn run
  "Validate and stage the five public homepage files."
  {:org.babashka/cli {:spec {:site {:desc "New directory under an existing parent" :coerce :string}}
                      :require [:site] :restrict true}}
  [{:keys [site] :as opts}]
  (when (or (str/blank? site) (seq (get-in (meta opts) [:org.babashka/cli :args])))
    (fail "Specify a new directory with --site PATH."))
  (try
    (stage "docs" site)
    (catch java.io.IOException e
      (fail (str "Cannot stage homepage: " e)))))
(ns tasks.homepage)
