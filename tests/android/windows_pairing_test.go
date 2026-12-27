package link

// Applied only as an overlay to the Windows engine's tests by windows_interop.py.
// No substitute for the handshake, comparison, confirmations or messages.
import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestWindowsAndroidService(t *testing.T) {
	for _, api := range []string{"29", "35"} {
		t.Run("Android-API-"+api, func(t *testing.T) {
			d := makeNamed(t, "Windows")
			listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, os.Getenv("SYNKO_JAVA"),
				"-Xmx256m", "-XX:ActiveProcessorCount=2", "-XX:+UseSerialGC",
				"-Dfile.encoding=UTF-8", "-Drobolectric.offline=true",
				"-Drobolectric.enabledSdks="+api, "-Drobolectric.dependency.dir="+os.Getenv("SYNKO_ANDROID_CACHE"),
				"-Dsynko.test.port="+fmt.Sprint(listener.Addr().(*net.TCPAddr).Port),
				"-cp", os.Getenv("SYNKO_ANDROID_CP"), "org.junit.runner.JUnitCore",
				"br.com.synko.previa.WindowsPairingTest")
			child.Dir = os.Getenv("SYNKO_ANDROID_WORK")
			r, _ := launch(t, child)
			read := func() string {
				t.Helper()
				const prefix = "SYNKO-TEST "
				for r.Scan() {
					line := r.Text()
					if strings.HasPrefix(line, prefix) {
						return strings.TrimPrefix(line, prefix)
					}
					if line != "" {
						t.Log(line)
					}
				}
				t.Fatal("Android test closed its pipe early")
				return ""
			}
			for i := 0; i < 3; i++ {
				listener.SetDeadline(time.Now().Add(38 * time.Second))
				conn, err := listener.Accept()
				if err != nil {
					t.Fatal(err)
				}
				d.startLocal(conn, false)
				if i < 2 {
					result := read()
					event := d.event("state")
					digits, _ := event["code"].(string)
					if event["state"] != "pair" || len(digits) != 8 || result != "code "+digits {
						t.Fatal("different confirmation screens")
					}
					if i == 0 {
						d.post(object{"k": "reject", "code": digits})
						if read() != "rejected" || !d.idle() || d.Paired.Token != "" {
							t.Fatal("refusal did not clear unconfirmed session")
						}
						continue
					}
					if read() != "approved" {
						t.Fatal("phone did not approve")
					}
					if sid, _, _ := d.snapshot(); sid != "" {
						t.Fatal("online before Windows approval")
					}
					d.post(object{"k": "approve", "code": digits})
				}
				until(t, "online", func() bool { sid, _, _ := d.snapshot(); return sid != "" })
				if d.event("state")["code"] != "" {
					t.Fatal("stale code on the computer")
				}
				pc, phone := fmt.Sprint("pc-", i), fmt.Sprint("phone-", i)
				d.send(pc)
				if read() != "messages" {
					t.Fatal("missing delivery on phone")
				}
				until(t, "bidirectional acknowledgements", func() bool { return d.has(pc, "done", true) && d.has(phone, "done", false) })
				d.post(object{"k": "disconnect"})
			}
			for r.Scan() {
				if s := r.Text(); s != "" && !strings.HasPrefix(s, "SYNKO-TEST ") {
					t.Log(s)
				}
			}
			if err := child.Wait(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
