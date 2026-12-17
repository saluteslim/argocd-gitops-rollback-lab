// This read-only helper is for a disposable lab network, not a public Git service.
package main

import (
	"log"
	"net/http"
	"net/http/cgi"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: git-smart LISTEN_ADDR REPOSITORY_ROOT")
	}
	output, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		log.Fatal(err)
	}
	backend := &cgi.Handler{
		Path: filepath.Join(strings.TrimSpace(string(output)), "git-http-backend"),
		Dir:  os.Args[2],
		Env:  []string{"GIT_PROJECT_ROOT=" + os.Args[2], "GIT_HTTP_EXPORT_ALL=1"},
	}
	server := &http.Server{
		Addr:              os.Args[1],
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      35 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			advertise := r.Method == "GET" && r.URL.Path == "/repo.git/info/refs" && r.URL.Query().Get("service") == "git-upload-pack"
			fetch := r.Method == "POST" && r.URL.Path == "/repo.git/git-upload-pack"
			if !advertise && !fetch {
				http.NotFound(w, r)
				return
			}
			backend.ServeHTTP(w, r)
		}),
	}
	log.Fatal(server.ListenAndServe())
}
