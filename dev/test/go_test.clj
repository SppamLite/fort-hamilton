(ns test.go-test
  (:require [babashka.fs :as fs]
            [babashka.process :as process]
            [clojure.test :refer [deftest is testing]]
            [test.fixtures :as fixtures]))

(deftest multi-command-tasks
  (fs/with-temp-dir [dir]
    (fixtures/project dir)
    (let [tool (fs/file dir "fake tool")
          log (fs/file dir "calls")
          env {"GO" (str tool) "GOLANGCI_LINT" (str tool) "GOWORK" "invalid"}
          scan "off 0 run golang.org/x/vuln/cmd/govulncheck@v1.11.0"]
      (spit tool "#!/bin/sh\necho \"$GOWORK $CGO_ENABLED $*\" >> calls\nexit \"$FAKE_EXIT\"\n")
      (fs/set-posix-file-permissions tool "rwx------")
      (doseq [[task commands] {"race" ["off 1 test -mod=readonly -race ./..."
                                       "off 1 -C examples/secret-api test -mod=readonly -race ./..."]
                               "vuln" [(str scan " -test ./...")
                                       (str scan " -C examples/secret-api -test ./...")]
                               "lint" ["off 0 config verify --config .golangci.yml"
                                       "off 0 run --config .golangci.yml ./..."]}
              status [0 7]]
        (testing (str task " with tool exit " status)
          (spit log "")
          (let [opts {:dir (str dir) :extra-env (assoc env "FAKE_EXIT" (str status))}
                {:keys [exit err]} (process/sh opts "bb" task)]
            (is (= (zero? status) (zero? exit)) err)
            (is (= (if (zero? status) commands (take 1 commands))
                   (fs/read-all-lines log)))))))))
