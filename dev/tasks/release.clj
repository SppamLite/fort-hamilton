(ns tasks.release
  (:require [babashka.fs :as fs]
            [babashka.process :refer [shell]]
            [clojure.string :as str]
            [tasks.cli :as cli]
            [tasks.go :as g]
            [tasks.tools :as tools]))

(defn- build [args snapshot?]
  (cli/no-args! args)
  (let [tool (tools/install :goreleaser)
        opts {:extra-env {"GO" (or (System/getenv "GO") "go") "GOWORK" "off"}}]
    (shell opts tool "check")
    (apply shell opts tool "release" "--clean" "--skip=publish" (when snapshot? ["--snapshot"]))
    (shell {:dir "dist"} "sha256sum" "--strict" "-c" "SHA256SUMS")))

(defn snapshot [opts] (build opts true))
(defn tagged [opts] (build opts false))

(defn check-snapshot
  "Check static Linux amd64 linkage, help and exact Fort version output."
  {:org.babashka/cli {:spec {:binary {:coerce :string :desc "Path to the built Fort executable"}
                             :version {:coerce [:string] :desc "Expected version including the v prefix"}}
                      :require [:binary :version] :restrict true}}
  [{:keys [binary] :as opts}]
  (let [version (cli/single opts :version)
        path (str (fs/absolutize binary))
        description (:out (shell {:extra-env {"LC_ALL" "C"} :out :string} "file" "-b" path))]
    (when-not (re-find #"ELF.*x86-64.*statically linked" description)
      (throw (ex-info (str "Expected a static Linux amd64 executable, got: " description) {:babashka/exit 1})))
    (shell {:out :string} path "--help")
    (let [actual (:out (shell {:out :string} path "--version"))
          expected (str "fort (" version ")\n")]
      (when-not (= expected actual)
        (throw (ex-info (str "Expected " (pr-str expected) ", got " (pr-str actual)) {:babashka/exit 1}))))))

(defn check-packages
  "Compare existing packages and checksums with the original build in dist/."
  {:org.babashka/cli {:spec {:tag {:coerce [:string] :desc "Require the release archive name and this exact tag"}}
                      :restrict true}}
  [opts]
  (let [tag (cli/single opts :tag)]
    (when (and tag (str/blank? tag))
      (throw (ex-info "Usage: bb check-packages [--tag TAG]" {:babashka/exit 2})))
    (try
      (apply g/go {} "run" "-mod=readonly" "./dev/packages" (when tag [tag]))
      (catch clojure.lang.ExceptionInfo e
        ;; The verifier already printed the mismatch on stderr.
        (if-let [exit (:exit (ex-data e))]
          (throw (ex-info "Package verification failed." {:babashka/exit exit}))
          (throw e))))))
