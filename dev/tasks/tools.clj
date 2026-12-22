(ns tasks.tools
  (:require [babashka.fs :as fs]
            [babashka.process :refer [shell]]))

(def pins
  {:goreleaser {:version "v2.20.6" :repo "goreleaser/goreleaser"
                :asset "goreleaser_Linux_x86_64.tar.gz" :member "goreleaser"
                :sha256 "73322553fcadde34cb79b8f889d97f08065d9eb33d54aa99a14500fd3c3def02"}
   :shellcheck {:version "v0.12.0" :repo "koalaman/shellcheck"
                :asset "shellcheck-%s.linux.x86_64.tar.gz" :member "shellcheck-%s/shellcheck"
                :sha256 "11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e"}
   :shfmt {:version "v3.15.0" :repo "mvdan/sh"
           :asset "shfmt_%s_linux_amd64"
           :sha256 "f2492d84c0608cccadabf7b1f94f0b669352f17c5d19ecac5f1418b6835f5e41"}})

(defn download [url file]
  (shell "curl" "-fsSL" "--proto" "=https" "--max-time" "120" "-o" (str file) url))

(defn install
  ([tool] (install ".tools" tool (pins tool)))
  ([cache tool {:keys [version repo asset member sha256]}]
   (let [target (fs/path cache (str (name tool) "-" version))]
     (when-not (and (fs/regular-file? target {:nofollow-links true}) (fs/executable? target))
       (fs/create-dirs cache)
       (fs/with-temp-dir [dir {:dir cache :prefix "download."}]
         (let [file (fs/file dir "asset")
               binary (if member (fs/file dir "binary") file)
               url (str "https://github.com/" repo "/releases/download/" version "/" (format asset version))]
           (download url file)
           (let [result (shell {:dir (str dir) :in (str sha256 "  asset\n") :continue true}
                               "sha256sum" "--strict" "--status" "-c" "-")]
             (when-not (zero? (:exit result))
               (throw (ex-info (str "SHA-256 verification failed for " url) {:babashka/exit 1}))))
           (when member
             (shell {:out binary} "tar" "-xOzf" (str file) (format member version)))
           (fs/set-posix-file-permissions binary "rwxr-xr-x")
           (fs/move binary target {:atomic-move true}))))
     (str target))))
(ns tasks.tools)