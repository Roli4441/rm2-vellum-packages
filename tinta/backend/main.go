// Tinta's reMarkable backend: an AppLoad backend that talks to KRÉTA and hands
// the QML frontend ready-made JSON.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: entry <appload-socket> | dev-fake <kamu-url>|off | dev-login <kamu-url> | dump")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "dev-login":
		if len(os.Args) != 3 {
			err = fmt.Errorf("usage: entry dev-login <kamu-url>")
		} else {
			err = devLogin(os.Args[2])
		}
	case "dev-fake":
		if len(os.Args) != 3 {
			err = fmt.Errorf("usage: entry dev-fake <kamu-url>|off")
		} else {
			err = devFake(os.Args[2])
		}
	case "dump":
		err = dump()
	default:
		err = serve(os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tinta:", err)
		os.Exit(1)
	}
}

func serve(socketPath string) error {
	frontend, err := dialFrontend(socketPath)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &app{store: store{dir: defaultDataDir()}, sink: frontend.send, now: time.Now}
	for {
		msg, err := frontend.read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if msg.Type == msgSystemTerminate {
			// Leave only once AppLoad has closed its end: exiting first lets
			// its socket thread tear the app down at the same time as the GUI
			// thread, which can crash xochitl.
			frontend.waitClosed(5 * time.Second)
			return nil
		}
		a.handle(ctx, msg)
	}
}

// devFake points this tablet at the fake server, or back at KRÉTA with "off".
func devFake(baseURL string) error {
	if baseURL == "off" {
		baseURL = ""
	}
	return store{dir: defaultDataDir()}.setFakeHost(strings.TrimRight(baseURL, "/"))
}

// devLogin logs in to the fake server with its made-up student, as the login
// screen would.
func devLogin(baseURL string) error {
	if err := devFake(baseURL); err != nil {
		return err
	}
	st := store{dir: defaultDataDir()}
	acc, err := login(context.Background(), st.hosts(), credentials{Institute: "teszt", Username: "diak", Password: "kamu"})
	if err != nil {
		return err
	}
	return st.saveAccount(acc)
}

// dump prints one synced view for the QML preview.
func dump() error {
	st := store{dir: defaultDataDir()}
	acc, err := st.loadAccount()
	if err != nil {
		return err
	}
	if acc == nil {
		return fmt.Errorf("no account: run dev-login first")
	}
	a := &app{store: st, now: time.Now}
	data, err := a.fetchView(context.Background(), acc)
	if err != nil {
		return err
	}
	fmt.Println(data)
	return nil
}
