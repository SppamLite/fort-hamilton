(ns tasks.build
  (:require [babashka.process :refer [shell]]
            [tasks.cli :as cli]
            [tasks.go :as g]))

(defn clean [opts]
  (cli/no-args! opts)
  (shell "rm" "-f" "./fort"))

(defn executable [version]
  (when-not (re-matches #"[A-Za-z0-9][A-Za-z0-9._+-]*" version)
    (throw (ex-info "Use a version label such as v1.2.3 or development." {:babashka/exit 2})))
  (g/go {"CGO_ENABLED" "0" "GOOS" "linux" "GOARCH" "amd64"}
        "build" "-mod=readonly" "-trimpath"
        "-ldflags" (str "-X main.version=" version) "-o" "fort" "./cmd/fort"))

(defn run
  "Build the Linux amd64 Fort executable."
  {:org.babashka/cli
   {:spec {:version {:desc "Version shown by fort --version (default: development)"
                     :coerce [:string]}}
    :restrict true}}
  [opts]
  (executable (or (cli/single opts :version) "development")))
