(ns tasks.debian
  (:require [babashka.fs :as fs]
            [babashka.process :refer [shell]]
            [clojure.string :as str]
            [tasks.build :as build]
            [tasks.go :as g]))

(def ^:private default-kit ".tools/debian13-acceptance")
(def ^:private smoke "examples/podman-secrets-smoke")

(defn- assemble [kit binary]
  (when-not binary (build/run {:version "development"}))
  (fs/copy (or binary "fort") (fs/path kit "fort"))
  (g/go {"CGO_ENABLED" "0" "GOOS" "linux" "GOARCH" "amd64"}
        "test" "-mod=readonly" "-trimpath" "-c" "-o" (str (fs/path kit "fixtures.test"))
        (str "./" smoke))
  (doseq [driver ["fort-up.py" "offline.py"]]
    (fs/copy (fs/path smoke driver) kit))
  (shell {:dir kit :out (fs/file kit "SHA256SUMS")}
         "sha256sum" "fort" "fixtures.test" "fort-up.py" "offline.py"))

(defn run
  "Create a fresh Debian 13 kit. Never rebuild a supplied executable."
  {:org.babashka/cli {:spec {:kit {:coerce :string :desc "New kit directory (default: .tools/debian13-acceptance)"}
                             :binary {:coerce :string :desc "Copy this exact executable instead of building Fort"}}
                      :restrict true}}
  [{:keys [kit binary] :as opts}]
  (when (or (some str/blank? (vals opts)) (seq (get-in (meta opts) [:org.babashka/cli :args])))
    (throw (ex-info "Usage: bb debian-acceptance [--kit PATH] [--binary PATH]" {:babashka/exit 2})))
  (when (and binary (not (and (fs/regular-file? binary) (fs/executable? binary))))
    (throw (ex-info (str "Expected a Fort executable: " binary) {:babashka/exit 1})))
  (when-not kit (fs/create-dirs ".tools"))
  (let [dir (or kit default-kit)]
    (try
      (fs/create-dir dir {:posix-file-permissions "rwx------"})
      (catch java.io.IOException e
        (throw (ex-info (str "Cannot create a new kit directory: " (ex-message e)) {:babashka/exit 1}))))
    (try
      (assemble dir binary)
      (catch Exception e
        (fs/delete-tree dir)
        (throw e)))))
