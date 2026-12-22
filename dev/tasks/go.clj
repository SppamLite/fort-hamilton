(ns tasks.go
  (:require [babashka.process :as process]))

(def scanner "golang.org/x/vuln/cmd/govulncheck@v1.11.0")
(def linter "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0")

(defn go [env & args]
  (apply process/shell {:extra-env (assoc env "GOWORK" "off")}
         (or (System/getenv "GO") "go") args))

(defn race []
  (doseq [module [[] ["-C" "examples/secret-api"]]]
    (apply go {"CGO_ENABLED" "1"} (into module ["test" "-mod=readonly" "-race" "./..."]))))

(defn vuln []
  (doseq [module [[] ["-C" "examples/secret-api"]]]
    (apply go {"CGO_ENABLED" "0"} "run" scanner (into module ["-test" "./..."]))))

(defn golangci [command & args]
  (apply process/shell {:extra-env {"GOWORK" "off" "CGO_ENABLED" "0"}}
         (or (System/getenv "GOLANGCI_LINT") "golangci-lint") command args))

(defn lint []
  (golangci "config" "verify" "--config" ".golangci.yml")
  (golangci "run" "--config" ".golangci.yml" "./..."))
