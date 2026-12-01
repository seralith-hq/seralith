package ledger

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/seralith-hq/seralith/internal/keys"
)

func newLedger(t *testing.T) *Ledger {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestAppendAndVerify(t *testing.T) {
	l := newLedger(t)
	for i := 0; i < 5; i++ {
		if _, err := l.Append("session.started", "human:alice", "s1", map[string]int{"n": i}); err != nil {
			t.Fatal(err)
		}
	}
	head, err := l.Head()
	if err != nil || head.Seq != 5 {
		t.Fatalf("head=%+v err=%v", head, err)
	}
	rep, err := l.Verify(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() || rep.Entries != 5 || rep.Head != head.Hash {
		t.Fatalf("report = %+v", rep)
	}
}

func TestVerifyDetectsTampering(t *testing.T) {
	l := newLedger(t)
	for i := 0; i < 3; i++ {
		if _, err := l.Append("x", "a", "", map[string]string{"v": "original"}); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(l.Path())
	data = bytes.Replace(data, []byte("original"), []byte("modified"), 1)
	if err := os.WriteFile(l.Path(), data, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := l.Verify(nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.OK() || !strings.Contains(rep.Issues[0].Problem, "hash mismatch") {
		t.Fatalf("issues = %+v", rep.Issues)
	}
}

func TestVerifyDetectsDeletion(t *testing.T) {
	l := newLedger(t)
	for i := 0; i < 3; i++ {
		if _, err := l.Append("x", "a", "", nil); err != nil {
			t.Fatal(err)
		}
	}
	lines := strings.Split(strings.TrimSpace(readFile(t, l.Path())), "\n")
	kept := lines[0] + "\n" + lines[2] + "\n"
	if err := os.WriteFile(l.Path(), []byte(kept), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, _ := l.Verify(nil)
	if len(rep.Issues) != 2 {
		t.Fatalf("issues = %+v", rep.Issues)
	}
}

func TestCheckpoint(t *testing.T) {
	l := newLedger(t)
	k, _ := keys.Generate()
	if _, err := l.Checkpoint(k); err == nil {
		t.Fatal("checkpointed empty ledger")
	}
	if _, err := l.Append("x", "a", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Checkpoint(k); err != nil {
		t.Fatal(err)
	}
	ts := keys.NewTrustStore()
	if _, err := ts.Add(k.Public(), "machine", keys.KindMachine); err != nil {
		t.Fatal(err)
	}
	rep, err := l.Verify(ts)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() || !rep.Anchored() || rep.Checkpoints != 1 || rep.Verified != 1 {
		t.Fatalf("report = %+v", rep)
	}
	other, _ := keys.Generate()
	ts2 := keys.NewTrustStore()
	if _, err := ts2.Add(other.Public(), "machine", keys.KindMachine); err != nil {
		t.Fatal(err)
	}
	rep2, _ := l.Verify(ts2)
	if rep2.Verified != 0 || !rep2.OK() || rep2.Anchored() || len(rep2.UntrustedKeys) != 1 || rep2.UntrustedKeys[0] != k.KeyID() {
		t.Fatalf("unknown checkpoint key report = %+v", rep2)
	}
	if rep3, _ := l.Verify(nil); rep3.Anchored() {
		t.Fatalf("ledger anchored without a trust store: %+v", rep3)
	}
}

func TestEntriesFilter(t *testing.T) {
	l := newLedger(t)
	for _, typ := range []string{"a", "b", "a", "a", "b"} {
		if _, err := l.Append(typ, "", "subj-"+typ, nil); err != nil {
			t.Fatal(err)
		}
	}
	got, err := l.Entries(Filter{Type: "a"})
	if err != nil || len(got) != 3 {
		t.Fatalf("got %d entries err=%v", len(got), err)
	}
	got, _ = l.Entries(Filter{Limit: 2})
	if len(got) != 2 || got[0].Seq != 4 || got[1].Seq != 5 {
		t.Fatalf("limit entries = %+v", got)
	}
	got, _ = l.Entries(Filter{Since: 3, Subject: "subj-b"})
	if len(got) != 1 || got[0].Seq != 5 {
		t.Fatalf("since entries = %+v", got)
	}
}

func TestConcurrentAppend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l, err := Open(path)
			if err != nil {
				t.Error(err)
				return
			}
			for i := 0; i < 25; i++ {
				if _, err := l.Append("x", "", "", strings.Repeat("y", 3000)); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	l, _ := Open(path)
	rep, err := l.Verify(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() || rep.Entries != 100 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestVerifyRejectsMissingTail(t *testing.T) {
	l, _ := checkpointed(t, 3, 2)
	lines := strings.Split(strings.TrimSpace(readFile(t, l.Path())), "\n")
	kept := strings.Join(lines[:len(lines)-1], "\n") + "\n"
	if err := os.WriteFile(l.Path(), []byte(kept), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := mustVerify(t, l)
	if rep.Anchored() || !rep.OK() {
		t.Fatalf("report = %+v", rep)
	}
	raw := mustReportJSON(t, rep)
	if !bytes.Contains(raw, []byte(`"anchored":false`)) || !bytes.Contains(raw, []byte(`"tailEntries":1`)) {
		t.Fatalf("report json = %s", raw)
	}
}

func TestVerifyRequiresAnchoredHead(t *testing.T) {
	l, k := checkpointed(t, 1, 2)
	rep := mustVerify(t, l)
	if rep.Anchored() || !rep.OK() || rep.Entries != 4 {
		t.Fatalf("report = %+v", rep)
	}

	entries := readEntries(t, l.Path())
	for i := 2; i < len(entries); i++ {
		entries[i].Data = []byte(`{"v":"replacement"}`)
	}
	relinkFrom(t, entries, 2)
	writeEntries(t, l.Path(), entries)

	rep = mustVerify(t, l)
	if rep.Anchored() || !rep.OK() {
		t.Fatalf("recomputed tail report = %+v", rep)
	}
	raw := mustReportJSON(t, rep)
	if !bytes.Contains(raw, []byte(`"anchored":false`)) || !bytes.Contains(raw, []byte(`"tailEntries":2`)) {
		t.Fatalf("report json = %s", raw)
	}

	if _, err := l.Checkpoint(k); err != nil {
		t.Fatal(err)
	}
	rep = mustVerify(t, l)
	if !rep.Anchored() || !rep.OK() {
		t.Fatalf("checkpoint at head report = %+v", rep)
	}
	raw = mustReportJSON(t, rep)
	if !bytes.Contains(raw, []byte(`"anchored":true`)) || !bytes.Contains(raw, []byte(`"tailEntries":0`)) {
		t.Fatalf("report json = %s", raw)
	}
}

func TestVerifyRejectsCheckpointSeqMismatch(t *testing.T) {
	l, k := checkpointed(t, 2, 0)
	entries := readEntries(t, l.Path())
	i := checkpointIndex(t, entries)
	cp := readCheckpoint(t, &entries[i])
	cp.Seq = entries[0].Seq
	cp.Head = entries[0].Hash
	resign(t, k, &cp)
	putCheckpoint(t, &entries[i], cp)
	entries[i].Subject = cp.Head
	hashEntry(t, &entries[i])
	writeEntries(t, l.Path(), entries)

	rep := mustVerify(t, l)
	if rep.OK() || !issueContains(rep, "checkpoint seq") {
		t.Fatalf("issues = %+v", rep.Issues)
	}
}

func TestVerifyRejectsCheckpointPrevMismatch(t *testing.T) {
	l, _ := checkpointed(t, 2, 0)
	entries := readEntries(t, l.Path())
	i := checkpointIndex(t, entries)
	entries[i].Prev = GenesisHash
	hashEntry(t, &entries[i])
	writeEntries(t, l.Path(), entries)

	rep := mustVerify(t, l)
	if rep.OK() || !issueContains(rep, "checkpoint prev") {
		t.Fatalf("issues = %+v", rep.Issues)
	}
}

func TestVerifyRejectsCheckpointActorMismatch(t *testing.T) {
	l, _ := checkpointed(t, 1, 0)
	entries := readEntries(t, l.Path())
	i := checkpointIndex(t, entries)
	entries[i].Actor = "ed25519:not-the-signing-key"
	relinkFrom(t, entries, i)
	writeEntries(t, l.Path(), entries)

	rep := mustVerify(t, l)
	if rep.OK() || !issueContains(rep, "checkpoint actor") {
		t.Fatalf("issues = %+v", rep.Issues)
	}
}

func TestVerifyRejectsCheckpointSubjectMismatch(t *testing.T) {
	l, _ := checkpointed(t, 1, 0)
	entries := readEntries(t, l.Path())
	i := checkpointIndex(t, entries)
	entries[i].Subject = GenesisHash
	relinkFrom(t, entries, i)
	writeEntries(t, l.Path(), entries)

	rep := mustVerify(t, l)
	if rep.OK() || !issueContains(rep, "checkpoint subject") {
		t.Fatalf("issues = %+v", rep.Issues)
	}
}

func TestVerifyWorkedExample(t *testing.T) {
	const pubPEM = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAZUKLXKRRh68k6jVr+vsqoSOaLdu87/g0Jezclun9+zM=
-----END PUBLIC KEY-----
`
	const entry1 = `{"seq":1,"time":"2026-03-01T12:00:01Z","type":"session.started","actor":"human:alice","subject":"s1","data":{"n":1},"prev":"0000000000000000000000000000000000000000000000000000000000000000","hash":"5ec20413919fcc9376c38c4d74d2b001b6c8c970c5f833e7c4319f8b101afd80"}`
	const entry2 = `{"seq":2,"time":"2026-03-01T12:00:02Z","type":"ledger.checkpoint","actor":"ed25519:674cd54f3b433ecbdcacf7996f322731","subject":"5ec20413919fcc9376c38c4d74d2b001b6c8c970c5f833e7c4319f8b101afd80","data":{"seq":1,"head":"5ec20413919fcc9376c38c4d74d2b001b6c8c970c5f833e7c4319f8b101afd80","keyid":"ed25519:674cd54f3b433ecbdcacf7996f322731","sig":"dUibIvhw6R6MLYHy4B98YtSltvC2qEnPMNmKtbG+JCUDgrutEUwJEKBs9KEpTuYD4uUZBR7BUHBWY45W+N/vDQ=="},"prev":"5ec20413919fcc9376c38c4d74d2b001b6c8c970c5f833e7c4319f8b101afd80","hash":"2dfbafcaea4614e80690d03b1495a7e98e169efd0bad0277c30ded8e5894399e"}`
	const entry3 = `{"seq":3,"time":"2026-03-01T12:00:03Z","type":"session.ended","actor":"human:alice","subject":"s1","prev":"2dfbafcaea4614e80690d03b1495a7e98e169efd0bad0277c30ded8e5894399e","hash":"c75101a8b4468e331db2de732483b00ff346d742f4bf8618c7031d9e724f1e60"}`

	pub, err := keys.ParsePublicPEM([]byte(pubPEM))
	if err != nil {
		t.Fatal(err)
	}
	ts := keys.NewTrustStore()
	if _, err := ts.Add(pub, "alice@example.com", keys.KindHuman); err != nil {
		t.Fatal(err)
	}
	l := newLedger(t)
	if err := os.WriteFile(l.Path(), []byte(entry1+"\n"+entry2+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := l.Verify(ts)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() || !rep.Anchored() || rep.TailEntries != 0 || rep.Verified != 1 {
		t.Fatalf("anchored example = %+v", rep)
	}
	if err := os.WriteFile(l.Path(), []byte(entry1+"\n"+entry2+"\n"+entry3+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err = l.Verify(ts)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() || rep.Anchored() || rep.TailEntries != 1 {
		t.Fatalf("tail example = %+v", rep)
	}
}

func TestVerifyRejectsCheckpointSignatureEncoding(t *testing.T) {
	l, _ := checkpointed(t, 1, 0)
	entries := readEntries(t, l.Path())
	i := checkpointIndex(t, entries)
	cp := readCheckpoint(t, &entries[i])
	for _, breakAt := range []string{"\n", "\r"} {
		name := "lf"
		if breakAt == "\r" {
			name = "cr"
		}
		t.Run(name, func(t *testing.T) {
			broken := cp
			broken.Sig = broken.Sig[:8] + breakAt + broken.Sig[8:]
			edited := append([]Entry(nil), entries...)
			putCheckpoint(t, &edited[i], broken)
			hashEntry(t, &edited[i])
			writeEntries(t, l.Path(), edited)

			rep := mustVerify(t, l)
			if rep.OK() || !issueContains(rep, "canonical base64") {
				t.Fatalf("issues = %+v", rep.Issues)
			}
		})
	}
}

type testLedger struct {
	*Ledger
	trust *keys.TrustStore
}

func checkpointed(t *testing.T, before, after int) (*testLedger, *keys.PrivateKey) {
	t.Helper()
	l := newLedger(t)
	k, err := keys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < before; i++ {
		if _, err := l.Append("session.started", "human:alice", "s1", map[string]int{"n": i}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Checkpoint(k); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < after; i++ {
		if _, err := l.Append("session.ended", "human:alice", "s1", map[string]int{"n": i}); err != nil {
			t.Fatal(err)
		}
	}
	ts := keys.NewTrustStore()
	if _, err := ts.Add(k.Public(), "machine", keys.KindMachine); err != nil {
		t.Fatal(err)
	}
	return &testLedger{Ledger: l, trust: ts}, k
}

func mustVerify(t *testing.T, l *testLedger) *Report {
	t.Helper()
	rep, err := l.Verify(l.trust)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func mustReportJSON(t *testing.T, rep *Report) []byte {
	t.Helper()
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func readEntries(t *testing.T, path string) []Entry {
	t.Helper()
	text := strings.TrimSpace(readFile(t, path))
	var out []Entry
	for _, line := range strings.Split(text, "\n") {
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func writeEntries(t *testing.T, path string, entries []Entry) {
	t.Helper()
	var buf bytes.Buffer
	for _, e := range entries {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(raw)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hashEntry(t *testing.T, e *Entry) {
	t.Helper()
	sum, err := e.ComputeHash()
	if err != nil {
		t.Fatal(err)
	}
	e.Hash = sum
}

func relinkFrom(t *testing.T, entries []Entry, from int) {
	t.Helper()
	for i := from; i < len(entries); i++ {
		if i > 0 {
			entries[i].Prev = entries[i-1].Hash
		}
		hashEntry(t, &entries[i])
	}
}

func checkpointIndex(t *testing.T, entries []Entry) int {
	t.Helper()
	for i := range entries {
		if entries[i].Type == TypeCheckpoint {
			return i
		}
	}
	t.Fatal("no checkpoint")
	return -1
}

func readCheckpoint(t *testing.T, e *Entry) Checkpoint {
	t.Helper()
	var cp Checkpoint
	if err := json.Unmarshal(e.Data, &cp); err != nil {
		t.Fatal(err)
	}
	return cp
}

func putCheckpoint(t *testing.T, e *Entry, cp Checkpoint) {
	t.Helper()
	raw, err := json.Marshal(cp)
	if err != nil {
		t.Fatal(err)
	}
	e.Data = raw
}

func resign(t *testing.T, k *keys.PrivateKey, cp *Checkpoint) {
	t.Helper()
	sig, err := k.Sign(checkpointMessage(cp.Seq, cp.Head))
	if err != nil {
		t.Fatal(err)
	}
	cp.Sig = base64.StdEncoding.EncodeToString(sig)
}

func issueContains(rep *Report, needle string) bool {
	for _, is := range rep.Issues {
		if strings.Contains(is.Problem, needle) {
			return true
		}
	}
	return false
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
