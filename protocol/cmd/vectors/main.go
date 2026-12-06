// SPDX-License-Identifier: MPL-2.0

// Command vectors regenerates the protocol fixtures using the extracted codecs.
// Usage: go run ./cmd/vectors OUTPUT_DIRECTORY CHALKIAS_CASES_JSON.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"time"

	protocolsig "github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/vectors"
	"lukechampine.com/blake3"
	"lukechampine.com/blake3/bao"

	transport "github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/blob"
	"github.com/oioio-space/inkwell/protocol/bridge"
	"github.com/oioio-space/inkwell/protocol/invite"
	"github.com/oioio-space/inkwell/protocol/trust"
)

type signer struct{ k ed25519.PrivateKey }

func (s signer) Public() ed25519.PublicKey { return s.k.Public().(ed25519.PublicKey) }
func (s signer) Sign(domain string, msg []byte) []byte {
	return ed25519.Sign(s.k, append([]byte("inkwell/"+domain+"/v1\x00"), msg...))
}

func seed(h string) signer {
	b, _ := hex.DecodeString(h)
	return signer{ed25519.NewKeyFromSeed(b)}
}

type vector struct {
	ID      string         `json:"id"`
	Status  string         `json:"status"`            // normative | proposed
	Enforce string         `json:"enforce,omitempty"` // migration step from which runners enforce it
	Context map[string]any `json:"context,omitempty"` // receiver state the verdict depends on
	Desc    string         `json:"description"`
	Decoder string         `json:"decoder,omitempty"`
	Input   string         `json:"input_hex,omitempty"`
	Verdict string         `json:"verdict"` // accept | reject
	Expect  map[string]any `json:"expect,omitempty"`
	Inputs  []string       `json:"inputs_hex,omitempty"` // several inputs (fold: ops in causal order)
	Current string         `json:"current_go,omitempty"` // behaviour of today's Go code when it differs
	Scope   string         `json:"scope,omitempty"`      // "transport": run only by implementations of the libp2p layer (spec §21)
	Events  []event        `json:"events,omitempty"`     // a state-machine script: inputs in order, each with its expected result
}

// event is one step of a state-machine script (linkprobe.json): the operation, its inputs and
// what the machine must answer.
type event map[string]any

type vectorFile struct {
	Spec    string   `json:"spec"`
	Version string   `json:"spec_version"`
	Gen     string   `json:"generator"`
	Keys    any      `json:"keys,omitempty"`
	Vectors []vector `json:"vectors"`
}

func hx(b []byte) string { return hex.EncodeToString(b) }

func b58(b []byte) string {
	const alpha = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	x := new(big.Int).SetBytes(b)
	var out []byte
	mod := new(big.Int)
	for x.Sign() > 0 {
		x.DivMod(x, big.NewInt(58), mod)
		out = append([]byte{alpha[mod.Int64()]}, out...)
	}
	for _, c := range b {
		if c != 0 {
			break
		}
		out = append([]byte{'1'}, out...)
	}
	return string(out)
}

// peerID is the libp2p PeerID of an Ed25519 key: base58btc(multihash identity(protobuf PublicKey)).
func peerID(pub ed25519.PublicKey) (string, []byte) {
	pb := append([]byte{0x08, 0x01, 0x12, 0x20}, pub...)
	mh := append([]byte{0x00, u8(len(pb))}, pb...)
	return b58(mh), mh
}

func hh(h trust.Hash) string { return hex.EncodeToString(h[:]) }

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// Checked wire-width conversions fail loudly if a fixture outgrows its encoding.
func u8(n int) byte {
	if n < 0 || n > math.MaxUint8 {
		panic("fixture integer overflows u8")
	}
	return byte(n)
}

func u16(n int) uint16 {
	if n < 0 || n > math.MaxUint16 {
		panic("fixture integer overflows u16")
	}
	return uint16(n)
}

func u32(n uint64) uint32 {
	if n > math.MaxUint32 {
		panic("fixture integer overflows u32")
	}
	return uint32(n)
}

func write(root *os.Root, name string, f vectorFile) {
	f.Spec = "inkwell protocol"
	f.Version = "2.0.0-draft.11" // spec.md revision 11
	f.Gen = "docs/protocol/vectors/generate.go.txt (real codecs; proposed vectors use encoders written from spec.md)"
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep "<", ">" and "&" readable in descriptions
	enc.SetIndent("", "  ")
	must(enc.Encode(f))
	must(root.WriteFile(name, buf.Bytes(), 0o640))
}

func verdict(err error) string {
	if err != nil {
		return "reject"
	}
	return "accept"
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: vectors OUTPUT_DIRECTORY CHALKIAS_CASES_JSON")
		if len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "-h") {
			return
		}
		os.Exit(2)
	}
	generate(os.Args[1], os.Args[2])
}

func generate(dir, casesPath string) {
	// Create the selected output directory through a filesystem root, then confine
	// all fixture writes to the selected directory itself.
	dir, err := filepath.Abs(filepath.Clean(dir))
	must(err)
	volume := filepath.VolumeName(dir) + string(filepath.Separator)
	fsRoot, err := os.OpenRoot(volume)
	must(err)
	defer func() { _ = fsRoot.Close() }()
	rel, err := filepath.Rel(volume, dir)
	must(err)
	must(fsRoot.MkdirAll(rel, 0o750))
	root, err := fsRoot.OpenRoot(rel)
	must(err)
	defer func() { _ = root.Close() }()
	A := seed("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60") // RFC 8032 §7.1 test 1
	B := seed("4ccd089b28ff96da9db6c346ec114e0f5b8a319f35aba624da8cf6ed4fb8a6fb") // RFC 8032 §7.1 test 2
	keys := map[string]any{
		"A": map[string]string{"seed_hex": "9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60", "public_hex": hx(A.Public()), "note": "RFC 8032 §7.1 TEST 1"},
		"B": map[string]string{"seed_hex": "4ccd089b28ff96da9db6c346ec114e0f5b8a319f35aba624da8cf6ed4fb8a6fb", "public_hex": hx(B.Public()), "note": "RFC 8032 §7.1 TEST 2"},
	}

	// ---- crypto ----
	var cv []vector
	msg := []byte("abc")
	sig := A.Sign("trust-op", msg)
	cv = append(cv, vector{
		ID: "sig-domain-1", Status: "normative", Desc: "Signature à séparation de domaine : Ed25519(seed A, \"inkwell/trust-op/v1\\x00\" || \"abc\")",
		Verdict: "accept", Expect: map[string]any{"domain": "trust-op", "message_hex": hx(msg), "signed_bytes_hex": hx(append([]byte("inkwell/trust-op/v1\x00"), msg...)), "public_hex": hx(A.Public()), "signature_hex": hx(sig)},
	})
	id := make([]byte, 32)
	id[0] = 1
	univ := make([]byte, 64)
	univ[0] = 1
	cv = append(cv, vector{
		ID: "ed25519-small-order-key", Status: "normative",
		Desc:    "Clé publique d'ordre petit (point neutre, 0x01 00…00) et signature R = neutre, S = 0 : vérifie pour tout message avec l'équation sans cofacteur. Une clé d'ordre petit DOIT être refusée partout où une clé entre dans le protocole.",
		Decoder: "public_key", Input: hx(id), Verdict: "reject",
		Expect:  map[string]any{"signature_hex": hx(univ), "message_hex": hx([]byte("anything"))},
		Current: fmt.Sprintf("crypto/ed25519.Verify returns %v: Go accepts today (finding)", ed25519.Verify(id, []byte("anything"), univ)),
	})
	// S + L
	L := []byte{0xed, 0xd3, 0xf5, 0x5c, 0x1a, 0x63, 0x12, 0x58, 0xd6, 0x9c, 0xf7, 0xa2, 0xde, 0xf9, 0xde, 0x14, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x10}
	s2 := append([]byte{}, sig...)
	carry := 0
	for i := range 32 {
		v := int(s2[32+i]) + int(L[i]) + carry
		s2[32+i] = u8(v & 0xff)
		carry = v >> 8
	}
	full := append([]byte("inkwell/trust-op/v1\x00"), msg...)
	cv = append(cv, vector{
		ID: "ed25519-noncanonical-s", Status: "normative", Desc: "Signature de sig-domain-1 avec S remplacé par S + L (non canonique) : DOIT être refusée (RFC 8032 §5.1.7).",
		Decoder: "signature", Input: hx(s2), Verdict: "reject", Expect: map[string]any{"public_hex": hx(A.Public()), "signed_bytes_hex": hx(full)},
	})
	pidA, mhA := peerID(A.Public())
	cv = append(cv, vector{
		ID: "peer-id-A", Status: "normative", Desc: "PeerID de la clé A : base58btc du multihash identité (0x00, 0x24) de la clé publique protobuf libp2p (0x08 0x01 0x12 0x20 || clé).",
		Decoder: "peer_id", Input: hx(mhA), Verdict: "accept", Expect: map[string]any{"peer_id": pidA, "public_hex": hx(A.Public())},
	})
	cv = append(cv, vector{
		ID: "small-order-keys", Status: "normative", Desc: "Les huit encodages canoniques des points d'ordre ≤ 8 (vérifiés avec filippo.io/edwards25519 v1.2.0 : [8]A = O). Chacun DOIT être refusé comme clé publique ; un encodage non canonique (re-encodage différent) DOIT l'être aussi.",
		Decoder: "public_key", Verdict: "reject", Expect: map[string]any{"keys_hex": []string{
			"0100000000000000000000000000000000000000000000000000000000000000",
			"ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
			"0000000000000000000000000000000000000000000000000000000000000000",
			"0000000000000000000000000000000000000000000000000000000000000080",
			"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
			"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc85",
			"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a",
			"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac03fa",
		}},
	})
	pidI, mhI := peerID(ed25519.PublicKey(id))
	cv = append(cv, vector{
		ID: "peer-id-small-order", Status: "normative", Desc: "PeerID dérivé de la clé neutre : tout le monde peut s'authentifier sous cette identité (la signature universelle passe la poignée de main Noise/TLS de libp2p). DOIT être refusé par le filtre de connexion, le décodage des PeerID, les ops de membres et les tickets.",
		Decoder: "peer_id", Input: hx(mhI), Verdict: "reject", Expect: map[string]any{"peer_id": pidI},
		Current: "go-libp2p v0.51.0 UnmarshalEd25519PublicKey + Verify accept it; inkwell p2p.KeyFromID accepts it (finding)",
	})
	cv = append(cv, vector{
		ID: "noncanonical-public-keys", Status: "normative", Enforce: "step-2", Desc: "Encodages non canoniques de y = p, y = p + 1 et du zéro négatif : refusés (§3.2, règle 2).",
		Decoder: "public_key", Verdict: "reject", Expect: map[string]any{"keys_hex": []string{
			"edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
			"eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
			"0100000000000000000000000000000000000000000000000000000000000080",
		}},
	})
	z := make([]byte, 32)
	z[0] = 2
	err = protocolsig.ValidatePublicKey(z)
	cv = append(cv, vector{
		ID: "off-curve-public-key", Status: "normative", Enforce: "step-2",
		Desc:    "y = 2 (02 00…00) : y < p et l'encodage n'est pas d'ordre petit, mais (y²−1)/(d·y²+1) n'est pas un carré : le point n'existe pas. Un filtre par plage et liste noire l'accepterait ; le décodage RFC 8032 §5.1.3 le refuse.",
		Decoder: "public_key", Input: hex.EncodeToString(z), Verdict: map[bool]string{true: "accept", false: "reject"}[err == nil],
		Expect: map[string]any{"reason": fmt.Sprint(err)},
	})
	for _, k := range []string{
		"edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"0100000000000000000000000000000000000000000000000000000000000080",
	} {
		b, _ := hex.DecodeString(k)
		if protocolsig.ValidatePublicKey(b) == nil {
			panic(k)
		}
	}
	casesPath = filepath.Clean(casesPath)
	casesRoot, err := os.OpenRoot(filepath.Dir(casesPath))
	must(err)
	defer func() { _ = casesRoot.Close() }()
	raw, err := casesRoot.ReadFile(filepath.Base(casesPath))
	if err != nil {
		panic(err)
	}
	var cases []struct {
		Message   string
		PubKey    string `json:"pub_key"`
		Signature string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		panic(err)
	}
	for i, c := range cases {
		m, _ := hex.DecodeString(c.Message)
		pk, _ := hex.DecodeString(c.PubKey)
		sig, _ := hex.DecodeString(c.Signature)
		goOK := ed25519.Verify(pk, m, sig)
		kerr := protocolsig.ValidatePublicKey(pk)
		ok := goOK && kerr == nil
		why := "ok"
		switch {
		case kerr != nil:
			why = "key: " + kerr.Error()
		case !goOK:
			why = "crypto/ed25519.Verify = false"
		}
		cv = append(cv, vector{
			ID: fmt.Sprintf("speccheck-%d", i), Status: "normative", Enforce: "step-2",
			Desc:    fmt.Sprintf("Cas %d de « Taming the many EdDSAs » (Chalkias et al. 2020, novifinancial/ed25519-speccheck cases.json) ; verdict = clé valide (§3.2) ET vérification sans cofacteur (§3.3).", i),
			Decoder: "signature+key", Verdict: map[bool]string{true: "accept", false: "reject"}[ok],
			Expect:  map[string]any{"message_hex": c.Message, "public_hex": c.PubKey, "signature_hex": c.Signature, "reason": why},
			Current: fmt.Sprintf("crypto/ed25519.Verify alone = %v", goOK),
		})
	}
	write(root, "crypto.json", vectorFile{Keys: keys, Vectors: cv})

	// ---- trust ops ----
	var tv []vector
	gen, pid := trust.Genesis(A, "Projet démo", "automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ")
	list := trust.New(pid)
	must(list.Apply(gen))
	genEnc := trust.Encode(gen)
	tv = append(tv, vector{
		ID: "op-genesis", Status: "normative", Desc: "Genèse signée par A ; ProjectID = SHA-256 de l'encodage complet (signature comprise) ; signée avec le projet nul.",
		Decoder: "trust_op", Input: hx(genEnc), Verdict: "accept", Expect: map[string]any{"hash_hex": hh(gen.Hash()), "project_id_hex": hx(pid[:]), "kind": 1, "role": 3, "lamport": 0},
	})
	add, err := list.IssueWith(A, trust.Op{Kind: trust.OpAdd, Subject: B.Public(), Role: trust.RoleWriter, Name: "Béa"})
	must(err)
	addEnc := trust.Encode(add)
	tv = append(tv, vector{
		ID: "op-add-writer", Status: "normative", Desc: "A ajoute B comme personne qui écrit (Add, rôle 2), parent = genèse, Lamport 1 ; signé sur ProjectID || corps.",
		Decoder: "trust_op", Input: hx(addEnc), Verdict: "accept", Expect: map[string]any{"hash_hex": hh(add.Hash()), "kind": 2, "role": 2, "lamport": 1, "signed_bytes_hex": hx(append(append([]byte("inkwell/trust-op/v1\x00"), pid[:]...), addEnc[:len(addEnc)-64]...))},
	})
	_, err = trust.Decode(append(append([]byte{}, addEnc...), 0))
	tv = append(tv, vector{ID: "op-trailing-byte", Status: "normative", Desc: "op-add-writer suivi d'un octet nul : refusé (décodage strict).", Decoder: "trust_op", Input: hx(append(append([]byte{}, addEnc...), 0)), Verdict: verdict(err)})
	v2 := append([]byte{}, addEnc...)
	v2[0] = 2
	_, err = trust.Decode(v2)
	tv = append(tv, vector{ID: "op-version-2-not-negotiated", Status: "normative", Desc: "Version d'op 2 (Seen) sans la capacité member-op/2 négociée : refusée.", Decoder: "trust_op", Input: hx(v2), Verdict: verdict(err)})
	bad := append([]byte{}, addEnc...)
	bad[len(bad)-1] ^= 1
	o, err := trust.Decode(bad)
	if err == nil {
		l2 := trust.New(pid)
		must(l2.Apply(gen))
		err = l2.Apply(o)
	}
	tv = append(tv, vector{ID: "op-bad-signature", Status: "normative", Desc: "op-add-writer avec le dernier bit de signature inversé : décodage accepté, application refusée (signature).", Decoder: "trust_op+apply", Input: hx(bad), Verdict: verdict(err), Expect: map[string]any{"error": fmt.Sprint(err)}})
	// sync messages
	s := trust.NewSync[string](list)
	have := s.OnPeerUp("p")[0].Data
	tv = append(tv, vector{ID: "sync-have", Status: "normative", Desc: "Message Have : type 1, compte u16, frontière (hash de op-add-writer).", Decoder: "trust_sync", Input: hx(have), Verdict: "accept"})
	empty := []byte{1, 0, 0}
	out, err := s.OnMessage("q", empty)
	must(err)
	tv = append(tv, vector{ID: "sync-ops", Status: "normative", Desc: "Réponse Ops à un Have vide : type 2, compte u16, puis (u16 longueur || op) pour la genèse et op-add-writer.", Decoder: "trust_sync", Input: hx(out[0].Data), Verdict: "accept", Expect: map[string]any{"ops": 2}})
	big := []byte{1, 1, 1}
	big = append(big, make([]byte, 257*32)...)
	_, err = trust.NewSync[string](list).OnMessage("r", big)
	tv = append(tv, vector{ID: "sync-have-too-many", Status: "normative", Desc: "Have annonçant 257 hachages (> 256), suivis de 257 hachages nuls : refusé.", Decoder: "trust_sync", Input: hx(big), Verdict: verdict(err)})
	write(root, "trust.json", vectorFile{Keys: keys, Vectors: tv})

	// ---- attestation ----
	var av []vector
	h1 := sha256.Sum256([]byte("change-1"))
	h2 := sha256.Sum256([]byte("change-2"))
	att, err := trust.NewAttestation(B, pid, "4NMNnkMhL8jXrdJ9jamS58PAVdXu", []trust.Hash{h2, h1}, 1730419200000)
	must(err)
	ae := trust.EncodeAttestation(att)
	av = append(av, vector{
		ID: "attest-valid", Status: "normative", Desc: "Attestation de B (écrit) sur deux têtes triées, Seq = 1730419200000 ; domaine \"attest\" ; corps = version || ProjectID || clé || Seq || doc || têtes.",
		Decoder: "attestation+verify", Input: hx(ae), Verdict: verdict(list.Verify(att)),
	})
	other := pid
	other[0] ^= 0xff
	att2 := att
	att2.Project = other
	av = append(av, vector{
		ID: "attest-wrong-project", Status: "normative", Desc: "attest-valid avec un autre ProjectID (signature recalculée inchangée) : refusé (mauvais projet).",
		Decoder: "attestation+verify", Input: hx(trust.EncodeAttestation(att2)), Verdict: verdict(list.Verify(att2)),
	})
	unsorted := append([]byte{}, ae...)
	// swap the two heads (offset: 1+32+32+8+2+len(doc)+2)
	off := 1 + 32 + 32 + 8 + 2 + len(att.Doc) + 2
	tmp := append([]byte{}, unsorted[off:off+32]...)
	copy(unsorted[off:off+32], unsorted[off+32:off+64])
	copy(unsorted[off+32:off+64], tmp)
	_, err = trust.DecodeAttestation(unsorted)
	av = append(av, vector{ID: "attest-heads-unsorted", Status: "normative", Desc: "Têtes non strictement croissantes : refusé au décodage.", Decoder: "attestation", Input: hx(unsorted), Verdict: verdict(err)})
	write(root, "attest.json", vectorFile{Keys: keys, Vectors: av})

	// policy.json is preserved: this branch has no policy codec.
	// ---- blob ----
	var bv []vector
	data := bytes.Repeat([]byte("inkwell "), 2048) // 16 KiB
	bh := blob.HashOf(data)
	w, _ := blob.Encode(blob.Want{Hash: bh, Offset: 0, Length: blob.GroupSize})
	bv = append(bv, vector{ID: "blob-want", Status: "normative", Desc: "Want du premier groupe (16 Kio) d'un blob de 16 Kio (\"inkwell \" × 2048), hash BLAKE3.", Decoder: "bulk", Input: hx(w), Verdict: "accept", Expect: map[string]any{"blake3_hex": hx(bh[:])}})
	sliceOf := func(data []byte, offset uint64, length uint32) blob.Slice {
		tree, hash := bao.EncodeBuf(data, 4, true)
		n := min(uint64(length), uint64(len(data))-offset)
		var out bytes.Buffer
		must(bao.ExtractSlice(&out, bytes.NewReader(data[offset:offset+n]), bytes.NewReader(tree), 4, offset, n))
		return blob.Slice{Hash: hash, Offset: offset, Length: u32(n), Bao: out.Bytes()}
	}
	sl := sliceOf(data, 0, blob.GroupSize)
	se, _ := blob.Encode(sl)
	bv = append(bv, vector{ID: "blob-slice", Status: "normative", Desc: "Slice répondant à blob-want : encodage Bao (longueur u64 LE, puis données) vérifiable contre le seul hash.", Decoder: "bulk", Input: hx(se), Verdict: "accept"})
	m, _ := blob.Encode(blob.Missing{Hash: bh})
	bv = append(bv, vector{ID: "blob-missing", Status: "normative", Desc: "Missing.", Decoder: "bulk", Input: hx(m), Verdict: "accept"})
	bz, _ := blob.Encode(blob.Busy{Hash: bh, Retry: time.Second})
	bv = append(bv, vector{ID: "blob-busy", Status: "normative", Desc: "Busy, nouvel essai dans 1000 ms.", Decoder: "bulk", Input: hx(bz), Verdict: "accept"})
	mis := append([]byte{}, w...)
	binary.BigEndian.PutUint32(mis[len(mis)-4:], blob.GroupSize+1)
	_, err = blob.Decode(mis)
	bv = append(bv, vector{ID: "blob-want-misaligned", Status: "normative", Desc: "Want de longueur 16385 (non multiple de 16 Kio) : refusé.", Decoder: "bulk", Input: hx(mis), Verdict: verdict(err)})
	tail := bytes.Repeat([]byte{0xab}, 70000)
	h := blob.HashOf(tail)
	w2, _ := blob.Encode(blob.Want{Hash: h, Offset: 65536, Length: blob.GroupSize})
	_, err = blob.Decode(w2)
	bv = append(bv, vector{ID: "want-final-group", Status: "normative", Desc: "WANT du dernier groupe d'un blob de 70 000 octets : offset 65 536, longueur 16 384 (entière, au-delà de la fin : permis).", Decoder: "bulk", Input: hx(w2), Verdict: verdict(err), Expect: map[string]any{"blake3_hex": hx(h[:])}})
	sl2 := sliceOf(tail, 65536, blob.GroupSize)
	se2, _ := blob.Encode(sl2)
	_, err = blob.Decode(se2)
	bv = append(bv, vector{
		ID: "slice-final-group", Status: "normative", Desc: "SLICE de ce dernier groupe : length = 4464 (< demandé, permis seulement parce que offset + length = taille) ; bao commence par la taille totale u64 LE = 70 000, qui DOIT égaler la taille attendue avant toute allocation.", Decoder: "bulk", Input: hx(se2), Verdict: verdict(err),
		Expect: map[string]any{"length": sl2.Length, "bao_total": binary.LittleEndian.Uint64(sl2.Bao), "bao_len": len(sl2.Bao)},
	})
	bv = append(bv, vector{ID: "slice-size-mismatch", Status: "proposed", Enforce: "step-5", Desc: "slice-final-group reçu alors que la taille attendue (index du projet) est 70 001 : refusé avant allocation (faute du pair).", Decoder: "bulk+expect", Context: map[string]any{"expected_size": 70001, "outstanding": map[string]any{"offset": 65536, "length": 16384}}, Input: hx(se2), Verdict: "reject"})
	bv = append(bv, vector{ID: "slice-unsolicited", Status: "proposed", Enforce: "step-5", Desc: "slice-final-group sans WANT en cours pour (pair, hash) : jeté sans vérifier Bao ; faute seulement si aucune demande de ce hash n'a été annulée depuis 60 s.", Decoder: "bulk+expect", Context: map[string]any{"expected_size": 70000, "outstanding": nil}, Input: hx(se2), Verdict: "reject"})
	bad2 := append([]byte{}, w2...)
	binary.BigEndian.PutUint32(bad2[len(bad2)-4:], 4464)
	_, err = blob.Decode(bad2)
	bv = append(bv, vector{ID: "want-final-group-exact", Status: "normative", Desc: "WANT du dernier groupe demandé à sa longueur exacte (4464) : refusé, une demande est toujours en groupes entiers.", Decoder: "bulk", Input: hx(bad2), Verdict: verdict(err)})
	write(root, "bulk.json", vectorFile{Vectors: bv})

	// ---- invite ----
	var iv []vector
	var secret [16]byte
	for i := range secret {
		secret[i] = u8(i)
	}
	hostStr, _ := peerID(A.Public())
	hostID := transport.PeerID(hostStr)
	tk := invite.Ticket{Expires: time.Unix(1730420100, 0), Host: hostID, Addrs: []string{"/ip4/192.0.2.7/udp/7419/quic-v1/p2p/" + string(hostID)}, Project: pid, Secret: secret, Role: trust.RoleWriter}
	text := tk.Text()
	_, err = invite.ParseText(text)
	iv = append(iv, vector{ID: "ticket-text", Status: "normative", Desc: "Texte d'invitation : \"inkwell1:\" + base32 sans remplissage de (version 1, drapeaux, rôle, ProjectID, secret, expiration u64, hôte, adresses).", Decoder: "ticket_text", Input: hx([]byte(text)), Verdict: verdict(err), Expect: map[string]any{"text": text}})
	for _, r := range []invite.Request{{Kind: invite.KindHello}, {Kind: invite.KindAsk, Name: "Béa"}, {Kind: invite.KindRedeem, Project: pid, Secret: secret, Name: "Béa"}} {
		e := r.Encode()
		_, err := invite.DecodeRequest(e)
		iv = append(iv, vector{ID: fmt.Sprintf("lobby-request-%d", r.Kind), Status: "normative", Desc: "Requête de salon (1 Hello, 2 Ask, 3 Redeem).", Decoder: "lobby_request", Input: hx(e), Verdict: verdict(err)})
	}
	rep := invite.Reply{Kind: invite.ReplyWelcome, RootURL: "automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ", Ops: []trust.Op{gen, add}}
	re := rep.Encode()
	_, err = invite.DecodeReply(re)
	iv = append(iv, vector{ID: "lobby-reply-welcome", Status: "normative", Desc: "Welcome : URL racine, puis ops (u32 longueur || op) dans l'ordre d'application.", Decoder: "lobby_reply", Input: hx(re), Verdict: verdict(err)})
	rf := invite.Reply{Kind: invite.ReplyRefused, Reason: invite.ReasonInvalid}.Encode()
	iv = append(iv, vector{ID: "lobby-reply-refused", Status: "normative", Desc: "Refused, raison 1 (ticket inutilisable).", Decoder: "lobby_reply", Input: hx(rf), Verdict: "accept"})
	write(root, "lobby.json", vectorFile{Vectors: iv})

	// ---- sync/2 streams (proposed: hand encoders, spec §5) ----
	pidb := pid[:]
	frame := func(t byte, body []byte) []byte {
		b := binary.BigEndian.AppendUint32(nil, u32(uint64(1+len(body))))
		return append(append(b, t), body...)
	}
	// One libp2p protocol ID per stream class (spec §5.1); only REPO and LARGE
	// streams carry a preamble. pre records the class of the input being built,
	// and the vector's context names the protocol the stream was opened with.
	protoOf := map[byte]string{1: "/inkwell/control/2.0.0", 2: "/inkwell/repo/2.0.0", 3: "/inkwell/presence/2.0.0", 4: "/inkwell/large/2.0.0"}
	var lastClass byte
	pre := func(class byte, gen uint32, extra ...uint32) []byte {
		lastClass = class
		if class == 1 || class == 3 {
			return []byte{}
		}
		b := binary.BigEndian.AppendUint32(nil, gen)
		for _, x := range extra {
			b = binary.BigEndian.AppendUint32(b, x)
		}
		return b
	}
	withProto := func(ctx map[string]any) map[string]any {
		out := map[string]any{"protocol": protoOf[lastClass]}
		maps.Copy(out, ctx)
		return out
	}
	tlv := func(b []byte, id uint16, v []byte) []byte {
		b = binary.BigEndian.AppendUint16(b, id)
		b = binary.BigEndian.AppendUint16(b, u16(len(v)))
		return append(b, v...)
	}
	caps := binary.BigEndian.AppendUint16(nil, 0x0001)
	caps = binary.BigEndian.AppendUint16(caps, 0x0a0a)
	v2only := tlv(nil, 0x0004, []byte{0, 2})                                          // VERSIONS = [2]
	nonce := tlv(nil, 0x0008, []byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}) // SESSION_NONCE (§5.1)
	htail := append(append([]byte{}, v2only...), nonce...)
	hello := frame(0x01, append(tlv(tlv(nil, 0x0001, pidb), 0x0002, caps), htail...))
	var sv []vector
	addS := func(id, desc, dec string, ctx map[string]any, in []byte, v string, exp map[string]any) {
		sv = append(sv, vector{ID: id, Status: "proposed", Enforce: "step-4", Desc: desc, Decoder: dec, Context: withProto(ctx), Input: hx(in), Verdict: v, Expect: exp})
	}
	addS("control-open", "Flux /inkwell/control/2.0.0 (sans préambule) : HELLO (PROJECT, CAPS = core/2 + GREASE 0x0A0A).", "sync2_stream", nil, append(pre(1, 0), hello...), "accept", map[string]any{"effective_caps": []int{1}, "project_id_hex": hx(pidb)})
	addS("control-no-hello", "Flux CONTROL dont la première trame n'est pas HELLO (GOAWAY) : refusé.", "sync2_stream", nil, append(pre(1, 0), frame(0x02, []byte{0x01})...), "reject", nil)
	capsNoCore := binary.BigEndian.AppendUint16(nil, 0x0a0a)
	addS("hello-without-core", "HELLO dont CAPS ne contient pas core/2 : GOAWAY NO_COMMON_CAPABILITY (les capacités de sécurité ne se négocient pas, §5.4).", "sync2_stream", nil, append(pre(1, 0), frame(0x01, append(tlv(tlv(nil, 0x0001, pidb), 0x0002, capsNoCore), htail...))...), "reject", map[string]any{"goaway": 5})
	addS("hello-unsorted-tlv", "HELLO dont les TLV ne sont pas strictement croissants : refusé.", "sync2_stream", nil, append(pre(1, 0), frame(0x01, append(tlv(tlv(nil, 0x0002, caps), 0x0001, pidb), htail...))...), "reject", nil)
	addS("hello-unknown-tlv", "HELLO avec un TLV inconnu 0x7A7A : accepté, ignoré.", "sync2_stream", nil, append(pre(1, 0), frame(0x01, tlv(append(tlv(tlv(nil, 0x0001, pidb), 0x0002, caps), htail...), 0x7a7a, []byte{0xde, 0xad}))...), "accept", nil)
	rmsg := []byte{0xa1, 0x64, 't', 'y', 'p', 'e', 0x6f, 'd', 'o', 'c', '-', 'u', 'n', 'a', 'v', 'a', 'i', 'l', 'a', 'b', 'l', 'e'}
	// LARGE body (§5.2): id u32 ; size u32 ; flags u8 ; root [32] ; change [32] ; doc str8.
	largeBody := func(id, size uint32, flags byte, root, change []byte, doc string) []byte {
		b := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, id), size)
		b = append(append(append(b, flags), root...), change...)
		return append(append(b, u8(len(doc))), doc...)
	}
	largeObj := bytes.Repeat([]byte{0xab}, 70000)
	bigRoot := blob.HashOf(largeObj)
	zero32 := make([]byte, 32)
	const largeDoc = "4NMNnkMhL8jXrdJ9jamS58PAVdXu"
	repoCtx := map[string]any{"session": "active", "gen": 2, "mode": "resetting"}
	addS("repo-open-next", "Flux /inkwell/repo/2.0.0 de préambule gen = 2 reçu en Resetting(2) : confirmation ; puis une trame REPO (message opaque pour ce décodeur) et une annonce LARGE{id 1, 70 000 octets, root BLAKE3, change nul, doc}.", "sync2_stream", repoCtx,
		append(append(pre(2, 2), frame(0x05, rmsg)...), frame(0x07, largeBody(1, 70000, 0, bigRoot[:], zero32, largeDoc))...), "accept", map[string]any{"gen": 2, "transition": "synced(2)"})
	addS("repo-gen-jump", "Flux REPO de génération 4 reçu en Synced(2) : refusé (h > gen + 1, PROTOCOL_VIOLATION).", "sync2_stream", map[string]any{"session": "active", "gen": 2, "mode": "synced"}, pre(2, 4), "reject", map[string]any{"goaway": 2})
	addS("repo-stale", "Flux REPO de génération 1 reçu en Synced(2) : flux réinitialisé sans sanction (ancien).", "sync2_stream", map[string]any{"session": "active", "gen": 2, "mode": "synced"}, pre(2, 1), "reject", map[string]any{"stream": "reset", "goaway": nil})
	addS("frame-wrong-stream", "Trame PRESENCE (0x06) sur un flux REPO : refusé (chaque type a sa classe de flux).", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x06, rmsg)...), "reject", map[string]any{"goaway": 2})
	addS("large-too-small", "Annonce LARGE de 65 536 octets (≤ seuil en ligne) : refusé.", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x07, largeBody(1, 65536, 0, bigRoot[:], zero32, largeDoc))...), "reject", nil)
	chg := sha256.Sum256(largeObj) // stands for the Automerge change hash covered by the preceding AUTHOR tuple
	addS("large-indivisible", "Annonce LARGE indivisible (bit 0) : objet = une seule modification de 70 000 octets, root = BLAKE3, change = son empreinte Automerge ; le receveur répond LARGE_REPLY 0 et la tire par le vrac (§7.2, §8.1).", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x07, largeBody(1, 70000, 1, bigRoot[:], chg[:], largeDoc))...), "accept", map[string]any{"indivisible": true})
	addS("large-indivisible-no-change", "Annonce indivisible dont change est nul : refusé (une modification indivisible nomme son empreinte).", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x07, largeBody(1, 70000, 1, bigRoot[:], zero32, largeDoc))...), "reject", nil)
	addS("large-flags-reserved", "Annonce LARGE avec un bit de drapeau réservé (0x02) : refusé.", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x07, largeBody(1, 70000, 2, bigRoot[:], zero32, largeDoc))...), "reject", nil)
	addS("large-advice", "Avis : annonce ordinaire de 209 715 200 octets (> r), root et change nuls ; l'émetteur n'en a pas fait passer les octets par le pont ; le receveur répond LARGE_REPLY 0 et passe aux pages (§7.2).", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x07, largeBody(1, 200<<20, 0, zero32, zero32, largeDoc))...), "accept", map[string]any{"advice": true})
	addS("large-ordinary-zero-root", "Annonce ordinaire ≤ r (70 000 octets) avec root nul : refusé (seul un avis a une racine nulle).", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x07, largeBody(1, 70000, 0, zero32, zero32, largeDoc))...), "reject", nil)
	addS("large-advice-with-root", "Avis (> r) portant une racine non nulle : refusé (un avis n'a ni racine ni empreinte).", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x07, largeBody(1, 200<<20, 0, bigRoot[:], zero32, largeDoc))...), "reject", nil)
	addS("large-indivisible-too-big", "Annonce indivisible de 16 777 217 octets : violation (la garde G1 interdit une modification de plus de 16 Mio) ; refus définitif.", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x07, largeBody(1, 16<<20+1, 1, bigRoot[:], chg[:], largeDoc))...), "reject", nil)
	addS("large-preamble-above-share", "Préambule d'un flux LARGE de 4 194 305 octets (> r = 4 Mio) : violation, seuls les objets ≤ r passent par un flux LARGE.", "sync2_stream", map[string]any{"session": "active", "gen": 2, "mode": "synced", "announced": map[string]any{"id": 1, "size": 4194305}}, pre(4, 2, 1, 4194305), "reject", nil)
	addS("large-preamble", "Préambule d'un flux /inkwell/large/2.0.0 : gen 2, id 1, taille 70 000 ; suivent exactement 70 000 octets bruts puis la fin du flux.", "sync2_stream", map[string]any{"session": "active", "gen": 2, "mode": "synced", "announced": map[string]any{"id": 1, "size": 70000}}, pre(4, 2, 1, 70000), "accept", nil)
	addS("large-unannounced", "Préambule LARGE dont (gen, id, taille) ne correspond à aucune annonce lue : le flux attend sans être lu jusqu'à l'annonce (au plus une en attente) ; une deuxième en attente est refusée.", "sync2_stream", map[string]any{"session": "active", "gen": 2, "mode": "synced", "announced": nil, "pending_large_streams": 1}, pre(4, 2, 2, 70000), "reject", nil)
	key := []byte(B.Public())
	author := append(append([]byte{}, key...), make([]byte, 16)...)
	author = binary.BigEndian.AppendUint16(author, 1)
	author = binary.BigEndian.AppendUint64(author, 1)
	hc := sha256.Sum256([]byte("change"))
	author = append(append(author, hc[:]...), make([]byte, 64)...)
	addS("author-frame", "Trame AUTHOR (0x09) : clé B, epoch nul, 1 tuple (seq 1, hash, signature nulle). Forme seulement : la signature est vérifiée à l'étape « preuve » (§12) et échoue ici.", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x09, author)...), "accept", map[string]any{"tuples": 1})
	addS("frame-too-large", "En-tête de trame annonçant 98 305 octets sur CONTROL : refusé avant allocation.", "sync2_stream", nil, append(pre(1, 0), binary.BigEndian.AppendUint32(nil, 98305)...), "reject", nil)
	addS("retired-type", "Type 0x08 (ancien REPO_RESET, retiré) : refusé ; un numéro retiré n'est jamais réattribué.", "sync2_stream", repoCtx, append(pre(2, 2), frame(0x08, []byte{0, 0, 0, 2, 2})...), "reject", nil)
	// ---- control frames (proposed, §5.2, §6.1, §6.2, §7.2) ----
	haveBody := append([]byte{1, 1}, binary.BigEndian.AppendUint16(nil, 1)...)
	ah := add.Hash()
	haveBody = append(haveBody, ah[:]...)
	addS("set-have", "SET (0x03) ensemble 1 (membres), kind 1 have : frontière = op-add-writer.", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x03, haveBody)...), "accept", map[string]any{"set": 1, "kind": "have"})
	objBody := append([]byte{1, 2}, binary.BigEndian.AppendUint16(nil, 1)...)
	objBody = binary.BigEndian.AppendUint16(objBody, u16(len(addEnc)))
	objBody = append(objBody, addEnc...)
	addS("set-objects", "SET ensemble 1, kind 2 objects : une op (op-add-writer).", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x03, objBody)...), "accept", map[string]any{"set": 1, "kind": "objects", "objects": 1})
	emptyDigest := sha256.Sum256(nil)
	digBody := append([]byte{5, 3}, binary.BigEndian.AppendUint32(nil, 0)...)
	digBody = append(digBody, emptyDigest[:]...)
	addS("set-digest", "SET ensemble 5 (preuves, plat), kind 3 digest : 0 objet, SHA-256 de la chaîne vide.", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x03, digBody)...), "accept", map[string]any{"set": 5, "kind": "digest"})
	addS("set-have-on-flat", "SET kind 1 (have) sur l'ensemble 5 (plat) : refusé, un ensemble plat n'a que digest.", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x03, append([]byte{5, 1}, 0, 0))...), "reject", nil)
	docB := []byte("4NMNnkMhL8jXrdJ9jamS58PAVdXu")
	aw := binary.BigEndian.AppendUint16(nil, u16(len(docB)))
	addS("attest-want", "ATTEST_WANT (0x0A) : doc str16.", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x0a, append(aw, docB...))...), "accept", nil)
	addS("attest-want-empty", "ATTEST_WANT de document vide : refusé (1 à 64 octets).", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x0a, []byte{0, 0})...), "reject", nil)
	addS("goaway-overloaded", "GOAWAY (0x02) code 0x07 OVERLOADED après HELLO.", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x02, []byte{0x07})...), "accept", map[string]any{"code": 7})
	addS("goaway-long", "GOAWAY de corps 2 octets : refusé (corps = 1 octet).", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x02, []byte{0x07, 0})...), "reject", nil)
	addS("large-reply-pull", "LARGE_REPLY (0x0B) génération 2, id 1, verdict 1 : le receveur a réservé, l'émetteur peut ouvrir le flux LARGE (§7.2). Une réponse d'une autre génération ne correspond à rien.", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x0b, append(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 2), 1), 1))...), "accept", map[string]any{"gen": 2, "id": 1, "verdict": 1})
	addS("large-reply-refuse", "LARGE_REPLY génération 2, id 1, verdict 0 : ne pas ouvrir le flux (objet plus grand que la part : pages d'historique ; ou modification indivisible : vrac).", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x0b, append(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 2), 1), 0))...), "accept", map[string]any{"gen": 2, "id": 1, "verdict": 0})
	addS("large-reply-bad-verdict", "LARGE_REPLY de verdict 2 : refusé.", "sync2_stream", nil, append(append(pre(1, 0), hello...), frame(0x0b, append(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 2), 1), 2))...), "reject", nil)
	write(root, "session.json", vectorFile{Vectors: sv})
	// ---- compatibility matrix (N14, spec §1.4): a 2.0 decoder facing 2.x/3.x bytes ----
	var xv []vector
	addX := func(id, desc string, ctx map[string]any, in []byte, v string, exp map[string]any) {
		xv = append(xv, vector{ID: id, Status: "proposed", Enforce: "step-4", Desc: desc, Decoder: "sync2_stream", Context: withProto(ctx), Input: hx(in), Verdict: v, Expect: exp})
	}
	helloV := func(versions []byte, extra ...[]byte) []byte {
		b := append(append(tlv(tlv(nil, 0x0001, pidb), 0x0002, caps), versions...), nonce...)
		for _, e := range extra {
			b = append(b, e...)
		}
		return append(pre(1, 0), frame(0x01, b)...)
	}
	helloWith := func(extra ...[]byte) []byte { return helloV(v2only, extra...) }
	addX("tlv-unknown-even", "HELLO 2.x avec un TLV inconnu d'identifiant pair (0x000C) : ignoré (extension compatible).", nil, helloWith(tlv(nil, 0x000c, []byte{1, 2})), "accept", nil)
	addX("tlv-unknown-odd-critical", "HELLO avec un TLV inconnu d'identifiant impair (0x000D : « à comprendre ») : GOAWAY UNSUPPORTED_CRITICAL, jamais une interprétation au hasard.", nil, helloWith(tlv(nil, 0x000d, []byte{1})), "reject", map[string]any{"goaway": 8})
	capsFuture := binary.BigEndian.AppendUint16(nil, 0x0001)
	capsFuture = binary.BigEndian.AppendUint16(capsFuture, 0x0a0a)
	capsFuture = binary.BigEndian.AppendUint16(capsFuture, 0x0100)
	addX("cap-unknown", "CAPS avec une capacité inconnue 0x0100 : ignorée (ensemble effectif = core/2).", nil, append(pre(1, 0), frame(0x01, append(tlv(tlv(nil, 0x0001, pidb), 0x0002, capsFuture), htail...))...), "accept", map[string]any{"effective_caps": []int{1}})
	vers := func(majors ...uint16) []byte {
		var b []byte
		for _, m := range majors {
			b = binary.BigEndian.AppendUint16(b, m)
		}
		return tlv(nil, 0x0004, b)
	}
	addX("versions-ok", "HELLO sur /inkwell/sync/2.0.0 avec VERSIONS = [2, 3] ; le receveur ne parle que 2 : accepté (2 est bien la plus haute commune).", map[string]any{"negotiated": "/inkwell/sync/2.0.0", "local_majors": []int{2}}, helloV(vers(2, 3)), "accept", nil)
	addX("versions-downgrade", "Même HELLO, mais le receveur parle aussi 3 : la négociation a donné 2 alors que 3 est commune → GOAWAY VERSION_DOWNGRADE (liaison de la négociation, comme RFC 9368).", map[string]any{"negotiated": "/inkwell/sync/2.0.0", "local_majors": []int{2, 3}}, helloV(vers(2, 3)), "reject", map[string]any{"goaway": 9})
	addX("versions-unsorted", "VERSIONS non strictement croissantes : refusé.", nil, helloV(vers(3, 2)), "reject", nil)
	addX("versions-missing", "HELLO sans VERSIONS : refusé (TLV obligatoire, §5.3).", nil, helloV(nil), "reject", nil)
	addX("nonce-missing", "HELLO sans SESSION_NONCE (0x0008) : refusé (TLV obligatoire, départage des sessions §5.1).", nil, append(pre(1, 0), frame(0x01, append(tlv(tlv(nil, 0x0001, pidb), 0x0002, caps), v2only...))...), "reject", nil)
	gr := append(append(pre(1, 0), hello...), frame(0x4a, []byte{0x13, 0x37})...)
	addX("frame-grease", "Trame GREASE 0x4A (plage ignorable 0x40–0x7F) après HELLO : ignorée.", nil, gr, "accept", nil)
	addX("frame-ignorable-unknown", "Trame inconnue 0x55 (plage ignorable) : ignorée, comptée (16 par minute et par pair au plus).", nil, append(append(pre(1, 0), hello...), frame(0x55, []byte{0})...), "accept", nil)
	addX("frame-critical-unknown", "Trame inconnue 0x30 (plage critique 0x01–0x3F, non négociée) : violation.", nil, append(append(pre(1, 0), hello...), frame(0x30, []byte{0})...), "reject", map[string]any{"goaway": 2})
	setFuture := []byte{6, 2, 0, 1, 0, 1, 0}
	addX("set-unknown", "SET d'identifiant 6 (ensemble futur, non négocié) : violation (le corps d'une trame critique ne s'étend que par capacité).", nil, append(append(pre(1, 0), hello...), frame(0x03, setFuture)...), "reject", map[string]any{"goaway": 2})
	v3 := append([]byte{}, addEnc...)
	v3[0] = 3
	obj := binary.BigEndian.AppendUint16([]byte{1, 2, 0, 1}, u16(len(v3)))
	addX("object-version-unknown", "SET « objects » portant une op de membre de version 3 (inconnue) : l'objet est ignoré sans sanction (jamais interprété comme une v1), la trame reste valide.", nil, append(append(pre(1, 0), hello...), frame(0x03, append(obj, v3...))...), "accept", map[string]any{"objects_ignored": 1})
	write(root, "compat.json", vectorFile{Vectors: xv})

	// ---- member-list fold (normative §4.9): real trust package, ops forged per §4.1 ----
	kseed := func(tag string) signer {
		h := sha256.Sum256([]byte("inkwell-test-" + tag))
		return signer{ed25519.NewKeyFromSeed(h[:])}
	}
	C, D := kseed("C"), kseed("D")
	forge := func(s signer, parents []trust.Op, tmpl trust.Op) trust.Op {
		var lam uint64
		for _, p := range parents {
			tmpl.Prev = append(tmpl.Prev, p.Hash())
			lam = max(lam, p.Lamport)
		}
		sort.Slice(tmpl.Prev, func(i, j int) bool { return bytes.Compare(tmpl.Prev[i][:], tmpl.Prev[j][:]) < 0 })
		tmpl.Lamport, tmpl.Author = lam+1, s.Public()
		enc := trust.Encode(tmpl)
		copy(tmpl.Sig[:], s.Sign("trust-op", append(append([]byte{}, pid[:]...), enc[:len(enc)-64]...)))
		return tmpl
	}
	members := func(ops []trust.Op) []map[string]any {
		l := trust.New(pid)
		for range ops { // any order: retry until nothing new is stored
			_, _ = l.ApplyAll(ops)
		}
		var out []map[string]any
		for _, m := range l.Members() {
			out = append(out, map[string]any{"public_hex": hx(m.Pub), "role": int(m.Role), "suspended": l.Suspended(m.Pub)})
		}
		return out
	}
	var fv []vector
	scen := func(id, desc string, ops ...trust.Op) {
		var in []string
		for _, o := range ops {
			in = append(in, hx(trust.Encode(o)))
		}
		rev := append([]trust.Op{}, ops...)
		for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
			rev[i], rev[j] = rev[j], rev[i]
		}
		want := members(ops)
		if a, b := fmt.Sprint(want), fmt.Sprint(members(rev)); a != b {
			panic("fold depends on order: " + id)
		}
		fv = append(fv, vector{ID: id, Status: "normative", Desc: desc, Decoder: "trust_fold", Inputs: in, Verdict: "accept", Expect: map[string]any{"members": want, "order_independent": true}})
	}
	addBadmin := forge(A, []trust.Op{gen}, trust.Op{Kind: trust.OpAdd, Subject: B.Public(), Role: trust.RoleAdmin, Name: "Béa"})
	scen("fold-seniority", "B (admin, plus récent) retire A (créateur, admin) : sans effet (règle 2) ; A et B restent admins.", gen, addBadmin,
		forge(B, []trust.Op{addBadmin}, trust.Op{Kind: trust.OpRemove, Subject: A.Public()}))
	addCw := forge(A, []trust.Op{addBadmin}, trust.Op{Kind: trust.OpAdd, Subject: C.Public(), Role: trust.RoleWriter, Name: "Cé"})
	scen("fold-concurrent-cut", "A retire B pendant que B ajoute D (concurrents) : l'ajout de B, qui n'a pas vu sa coupe, est mort (règle 3b) ; B et D ne sont pas membres, C écrit.", gen, addBadmin, addCw,
		forge(A, []trust.Op{addCw}, trust.Op{Kind: trust.OpRemove, Subject: B.Public()}),
		forge(B, []trust.Op{addCw}, trust.Op{Kind: trust.OpAdd, Subject: D.Public(), Role: trust.RoleWriter, Name: "Dé"}))
	scen("fold-revocation-beats-grant", "A passe C en lecture pendant que B le passe admin (concurrents) : le niveau le plus bas l'emporte (règle 4), C lit.", gen, addBadmin, addCw,
		forge(A, []trust.Op{addCw}, trust.Op{Kind: trust.OpSetRole, Subject: C.Public(), Role: trust.RoleReader}),
		forge(B, []trust.Op{addCw}, trust.Op{Kind: trust.OpSetRole, Subject: C.Public(), Role: trust.RoleAdmin}))
	scen("fold-last-admin", "A, seul admin, se retire : ignoré (règle 2, dernier admin) ; A reste admin.", gen,
		forge(A, []trust.Op{gen}, trust.Op{Kind: trust.OpRemove, Subject: A.Public()}))
	scen("fold-exit", "A se retire alors que B est admin : sortie (règle 3) ; A n'est plus membre, B reste admin.", gen, addBadmin,
		forge(A, []trust.Op{addBadmin}, trust.Op{Kind: trust.OpRemove, Subject: A.Public()}))
	addBw := forge(A, []trust.Op{gen}, trust.Op{Kind: trust.OpAdd, Subject: B.Public(), Role: trust.RoleWriter, Name: "Béa"})
	scen("fold-suspension", "A suspend B (écrit) : B suspendu, rôle gardé (règle 6).", gen, addBw,
		forge(A, []trust.Op{addBw}, trust.Op{Kind: trust.OpSuspend, Subject: B.Public()}))
	scen("fold-suspended-admin-backdates", "A suspend B (admin) pendant que B ajoute C (concurrents) : l'ajout de B est mort (règle 6, S3b) ; C n'est pas membre.", gen, addBadmin,
		forge(A, []trust.Op{addBadmin}, trust.Op{Kind: trust.OpSuspend, Subject: B.Public()}),
		forge(B, []trust.Op{addBadmin}, trust.Op{Kind: trust.OpAdd, Subject: C.Public(), Role: trust.RoleWriter, Name: "Cé"}))
	write(root, "fold.json", vectorFile{Keys: keys, Vectors: fv})

	// ---- objects of ADR 0031 (proposed layouts §4.5–§4.8; real Ed25519 and BLAKE3) ----
	var ov []vector
	epoch := bytes.Repeat([]byte{0x01}, 16)
	chHash := sha256.Sum256([]byte("change"))
	csig := func(s signer, seq uint64, h []byte) []byte {
		m := append(append(append([]byte{}, pid[:]...), s.Public()...), epoch...)
		m = append(binary.BigEndian.AppendUint64(m, seq), h...)
		return s.Sign("change", m)
	}
	ab := append(append([]byte{}, B.Public()...), epoch...)
	ab = binary.BigEndian.AppendUint16(ab, 1)
	ab = binary.BigEndian.AppendUint64(ab, 1)
	ab = append(append(ab, chHash[:]...), csig(B, 1, chHash[:])...)
	actor := blake3.Sum256(append(append(append([]byte("inkwell/actor/v2"), pid[:]...), B.Public()...), epoch...))
	ov = append(ov, vector{
		ID: "author-batch", Status: "proposed", Enforce: "step-8", Desc: "author_batch : clé B, epoch 01×16, un tuple (seq 1, hash), signature domaine « change » sur ProjectID || clé || epoch || seq || hash.", Decoder: "author_batch+verify", Input: hx(ab), Verdict: "accept",
		Expect: map[string]any{"actor_hex": hx(actor[:16]), "signed_bytes_hex": hx(append([]byte("inkwell/change/v1\x00"), append(append(append(append([]byte{}, pid[:]...), B.Public()...), epoch...), append(binary.BigEndian.AppendUint64(nil, 1), chHash[:]...)...)...))},
	})
	abBad := append([]byte{}, ab...)
	abBad[len(abBad)-1] ^= 1
	ov = append(ov, vector{ID: "author-batch-bad-sig", Status: "proposed", Enforce: "step-8", Desc: "author-batch avec le dernier bit de signature inversé : refusé.", Decoder: "author_batch+verify", Input: hx(abBad), Verdict: "reject"})
	h2b := sha256.Sum256([]byte("change-bis"))
	ha, hb := chHash[:], h2b[:]
	if bytes.Compare(ha, hb) > 0 {
		ha, hb = hb, ha
	}
	ev := append(append([]byte{1}, B.Public()...), epoch...)
	ev = binary.BigEndian.AppendUint64(ev, 1)
	ev = append(append(append(ev, ha...), csig(B, 1, ha)...), append(hb, csig(B, 1, hb)...)...)
	ov = append(ov, vector{ID: "evidence", Status: "proposed", Enforce: "step-8", Desc: "evidence_v1 : deux tuples de B pour (epoch, seq 1) avec deux empreintes différentes, hash_a < hash_b : preuve d'équivoque valable (249 octets).", Decoder: "evidence+verify", Input: hx(ev), Verdict: "accept", Expect: map[string]any{"length": len(ev)}})
	evSame := append(append([]byte{1}, B.Public()...), epoch...)
	evSame = binary.BigEndian.AppendUint64(evSame, 1)
	evSame = append(append(append(evSame, ha...), csig(B, 1, ha)...), append(append([]byte{}, ha...), csig(B, 1, ha)...)...)
	ov = append(ov, vector{ID: "evidence-same-hash", Status: "proposed", Enforce: "step-8", Desc: "Deux fois la même empreinte : refusé (hash_a < hash_b strict).", Decoder: "evidence+verify", Input: hx(evSame), Verdict: "reject"})
	anchorH := sha256.Sum256([]byte("anchor"))
	lo := []byte{1, 1}
	lo = append(lo, B.Public()...)
	lo = binary.BigEndian.AppendUint32(lo, 1)
	lo = binary.BigEndian.AppendUint16(lo, 1)
	lo = append(lo, 0, 1)
	lo = append(lo, ah[:]...)
	lo = append(lo, 0)
	lo = append(lo, anchorH[:]...)
	lo = append(lo, B.Sign("listing-op", append(append([]byte{}, pid[:]...), lo...))...)
	docID := blake3.Sum256(append(append(append(append([]byte("inkwell/doc/v1"), pid[:]...), B.Public()...), binary.BigEndian.AppendUint16([]byte{1}, 1)...), anchorH[:]...))
	ck1 := sha256.Sum256(docID[:16])
	ck2 := sha256.Sum256(ck1[:])
	ov = append(ov, vector{
		ID: "listing-variant", Status: "proposed", Enforce: "step-8", Desc: "listing_op_v1 : variante (sort 1) de B, position 1, slot 1, membres = op-add-writer, aucune décision, ancre = SHA-256(\"anchor\") ; DocId = BLAKE3(\"inkwell/doc/v1\" ‖ ProjectID ‖ auteur ‖ sort ‖ slot ‖ ancre)[:16].", Decoder: "listing_op+verify", Input: hx(lo), Verdict: "accept",
		Expect: map[string]any{"doc_id_hex": hx(docID[:16]), "document_id": b58(append(append([]byte{}, docID[:16]...), ck2[:4]...))},
	})
	loBad := append([]byte{}, lo...)
	binary.BigEndian.PutUint16(loBad[2+32+4:], 0)
	ov = append(ov, vector{ID: "listing-slot-zero", Status: "proposed", Enforce: "step-8", Desc: "Variante de slot 0 : refusée (1 ≤ slot ≤ Q, L3).", Decoder: "listing_op+verify", Input: hx(loBad), Verdict: "reject"})
	fa := append([]byte{1}, A.Public()...)
	fa = append(append(fa, 1), ah[:]...)
	var policyFile struct {
		Vectors []struct {
			Expect struct {
				Hash string `json:"hash_hex"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	policyJSON, err := vectors.FS.ReadFile("policy.json")
	must(err)
	must(json.Unmarshal(policyJSON, &policyFile))
	// The absent policy codec cannot regenerate this preserved future fixture.
	must(root.WriteFile("policy.json", policyJSON, 0o640))
	var ph trust.Hash
	phBytes, err := hex.DecodeString(policyFile.Vectors[0].Expect.Hash)
	must(err)
	copy(ph[:], phBytes)
	fa = append(append(fa, 1), ph[:]...)
	fa = append(fa, 1)
	fa = append(fa, docID[:16]...)
	fa = binary.BigEndian.AppendUint32(fa, 1)
	fa = append(fa, ph[:]...)
	fa = append(fa, A.Sign("final-ack", append(append([]byte{}, pid[:]...), fa...))...)
	ov = append(ov, vector{ID: "final-ack", Status: "proposed", Enforce: "step-8", Desc: "final_ack_v1 de A : membres = op-add-writer, décisions = policy-mode-approval, une entrée (doc, génération 1, purge = empreinte de la décision).", Decoder: "final_ack+verify", Input: hx(fa), Verdict: "accept"})
	// listing admission (L1–L5, Q): verdicts from §4.10, structured scenarios
	for _, sc := range []struct {
		id, desc, verdict string
		ctx               map[string]any
	}{
		{"admit-l4-reader", "Annonce d'un auteur qui lit seulement dans le pli de `members` : refusée (L4).", "reject", map[string]any{"author_role": "reader", "variants_before": 0, "quota_grants": 0, "slot": 1}},
		{"admit-l5-33rd", "33e variante sans octroi (Q = 32) : refusée (L5).", "reject", map[string]any{"author_role": "writer", "variants_before": 32, "quota_grants": 0, "slot": 33}},
		{"admit-l5-granted", "33e variante avec un octroi `quota/<clé>` debout dans le passé de `decisions` (Q = 64) : admise.", "accept", map[string]any{"author_role": "writer", "variants_before": 32, "quota_grants": 1, "slot": 33}},
		{"admit-l3-repeat", "Slot déjà utilisé sur la chaîne de l'auteur : refusée (L3).", "reject", map[string]any{"author_role": "writer", "variants_before": 1, "quota_grants": 0, "slot": 1, "slots_used": []int{1}}},
		{"admit-freeze", "Deux annonces de l'auteur à la même position : chaîne gelée à partir de cette position, la seconde n'est pas debout.", "reject", map[string]any{"author_role": "writer", "equivocation_at": 2, "position": 2}},
	} {
		ov = append(ov, vector{ID: sc.id, Status: "proposed", Enforce: "step-8", Desc: sc.desc, Decoder: "listing_admit", Context: sc.ctx, Verdict: sc.verdict})
	}
	write(root, "objects.json", vectorFile{Keys: keys, Vectors: ov})

	// ---- bridge (internal contract) ----
	var gv []vector
	payload := []byte{0xa1, 0x64, 't', 'y', 'p', 'e', 0x64, 's', 'y', 'n', 'c'}
	env, err := bridge.Encode(bridge.Envelope{Kind: bridge.Message, Peer: hostID, Payload: payload})
	must(err)
	gv = append(gv, vector{ID: "bridge-message", Status: "normative", Desc: "Enveloppe Message (interne) : version 1, type 3, longueur du pair, pair, charge opaque.", Decoder: "bridge_envelope", Input: hx(env), Verdict: "accept"})
	hp, _ := bridge.EncodeHeads(bridge.Heads{Doc: "4NMNnkMhL8jXrdJ9jamS58PAVdXu", Heads: [][32]byte{h1, h2}})
	env2, _ := bridge.Encode(bridge.Envelope{Kind: bridge.Attest, Peer: hostID, Payload: hp})
	gv = append(gv, vector{ID: "bridge-attest", Status: "normative", Desc: "Enveloppe Attest (webview → Go) : Heads = len(doc) u16 || doc || têtes.", Decoder: "bridge_envelope", Input: hx(env2), Verdict: "accept"})
	prs, _ := bridge.Encode(bridge.Envelope{Kind: bridge.Presence, Peer: hostID, Payload: payload})
	gv = append(gv, vector{ID: "bridge-presence", Status: "normative", Desc: "Enveloppe Presence (kind 13, webview → Go) : message éphémère, charge opaque inchangée, classe avec perte (OB-2, OB-3).", Decoder: "bridge_envelope", Input: hx(prs), Verdict: "accept"})
	_, err = bridge.Decode(append([]byte{2}, env[1:]...))
	gv = append(gv, vector{ID: "bridge-bad-version", Status: "normative", Desc: "Version d'enveloppe 2 : refusée.", Decoder: "bridge_envelope", Input: hx(append([]byte{2}, env[1:]...)), Verdict: verdict(err)})
	msgGen := append(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 7), 2), payload...) // session 7, generation 2
	gv = append(gv, vector{ID: "bridge-message-gen", Status: "proposed", Enforce: "step-6", Desc: "Message (kind 3) avec époque : payload = session u32 || generation u32 || message.", Decoder: "bridge_envelope", Input: hx(append(append([]byte{1, 3, u8(len(hostID))}, hostID...), msgGen...)), Verdict: "accept", Expect: map[string]any{"session": 7, "generation": 2}})
	adv := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 7), 2), 200<<20)
	adv = append(binary.BigEndian.AppendUint16(adv, u16(len("4NMNnkMhL8jXrdJ9jamS58PAVdXu"))), "4NMNnkMhL8jXrdJ9jamS58PAVdXu"...)
	gv = append(gv, vector{ID: "bridge-advice", Status: "proposed", Enforce: "step-6", Desc: "Advice (kind 19, webview → Go) : session u32 || generation u32 || size u32 || doc str16 ; un avis de 200 Mio annoncé sans faire passer les octets par le pont (§7.2).", Decoder: "bridge_envelope", Input: hx(append(append([]byte{1, 19, u8(len(hostID))}, hostID...), adv...)), Verdict: "accept", Expect: map[string]any{"session": 7, "generation": 2, "size": 200 << 20}})
	pd := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 7), 2)
	gv = append(gv, vector{ID: "bridge-peerdown-epoch", Status: "proposed", Enforce: "step-6", Desc: "PeerDown (kind 2) : session u32 || generation u32 ; un PeerDown ou un Credit d'une autre époque que la courante est ignoré (règle T).", Decoder: "bridge_envelope", Input: hx(append(append([]byte{1, 2, u8(len(hostID))}, hostID...), pd...)), Verdict: "accept", Expect: map[string]any{"session": 7, "generation": 2}})
	for _, lane := range []byte{0, 2} {
		c := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 7), 2)
		c = append(c, lane)
		c = binary.BigEndian.AppendUint64(c, 0)
		c = binary.BigEndian.AppendUint32(c, 4<<20)
		gv = append(gv, vector{ID: map[byte]string{0: "bridge-credit-lane", 2: "bridge-credit-bad-lane"}[lane], Status: "proposed", Enforce: "step-6", Desc: "Credit (kind 12) : session, génération, voie (0 en ligne, 1 LARGE), consommé, fenêtre.", Decoder: "bridge_envelope", Input: hx(append(append([]byte{1, 12, u8(len(hostID))}, hostID...), c...)), Verdict: map[byte]string{0: "accept", 2: "reject"}[lane], Expect: map[byte]map[string]any{0: {"session": 7, "generation": 2, "lane": 0, "window": 4 << 20}}[lane]})
	}
	gv = append(gv, linkVectors(hostID)...)
	write(root, "bridge-internal.json", vectorFile{Vectors: gv})

	// ---- linkprobe (spec §8.5) ----
	write(root, "linkprobe.json", vectorFile{Vectors: linkprobeVectors()})

	// ---- sync acceptance ACK (spec §8.7, block PU1) ----
	write(root, "syncack.json", vectorFile{Vectors: syncAckVectors()})

	// ---- inbound order of a peer's sync streams (spec §8.7.3, §8.7.4, block PU1b) ----
	write(root, "syncorder.json", vectorFile{Vectors: syncOrderVectors()})

	// ---- lifecycle of an inbound stream on the ordered lanes (spec §8.1, §8.7.3, §16.1, block PU1c) ----
	write(root, "inbound.json", vectorFile{Vectors: inboundVectors()})

	// ---- superseded connection's liveness proof (spec §8.7.4, block HP1c, rule P-15) ----
	write(root, "supersede.json", vectorFile{Vectors: supersedeVectors()})

	// ---- admission of connections (spec §16.1, block RF1) ----
	write(root, "admit.json", vectorFile{Vectors: admitVectors()})

	// ---- directup (spec §8.6) ----
	write(root, "directup.json", vectorFile{Vectors: directupVectors()})

	// ---- the lobby's decisions and the joiner's retry (spec §8.2, block IV1); the invitation by code v2 (§8.4, PQ1e) ----
	write(root, "invite.json", vectorFile{Vectors: append(inviteVectors(), inviteV2Vectors()...)})

	// ---- hybrid signatures and the key binding of the member list (spec §3.5, §4.11, block PQ1c, ADR 0048) ----
	var rfc map[string]string
	rawRFC, err := casesRoot.ReadFile("composite-rfc10073.json")
	must(err)
	must(json.Unmarshal(rawRFC, &rfc))
	hk, hv := hybridVectors(A, B, rfc)
	write(root, "hybrid.json", vectorFile{Keys: hk, Vectors: hv})

	// ---- the attestation, version 2 (spec §4.12, block PQ1d2a, ADR 0048) ----
	ak, av := attestV2Vectors(A, B)
	write(root, "attest_v2.json", vectorFile{Keys: ak, Vectors: av})

	// ---- the link proof (spec §8.8, block PQ1f, ADR 0049) ----
	lk, lv := linkProofVectors(A, B)
	write(root, "linkproof.json", vectorFile{Keys: lk, Vectors: lv})

	// ---- the hybrid lobby: ticket v2, the request's key, the Welcome stream (spec §8.3, §8.9, block PQ1d2b) ----
	l2k, l2v := lobby2Vectors(A, B)
	write(root, "lobby2.json", vectorFile{Keys: l2k, Vectors: l2v})

	fmt.Println("ok")
}

// linkVectors are the Links (kind 20) cases: two peers, one direct with
// figures and one relayed with no measure, and the payloads the decoder
// refuses.
func linkVectors(local transport.PeerID) []vector {
	direct := bridge.Link{
		Peer: "peer-a", Path: bridge.PathDirect, Quality: bridge.QualityFair, PathAgeMs: 61000,
		Upgrades: 2, Fallbacks: 1, RTTMs: 180, RTTVarMs: 25, RTTAgeMs: 900, LossPermille: 42,
		LossScope: bridge.LossScopePath, UpMs: 120000, Downs10m: 1, DownsTotal: 4, LastDownMs: 8000,
		Resyncs10m: 1, Resyncs: 3, PendingMsgs: 2, PendingBytes: 4096, OldestPendingMs: 150,
		SendFailures: 5, Resets: 1,
	}
	relayed := bridge.Link{
		Peer: "peer-b", Path: bridge.PathRelayed, Quality: bridge.QualityUnknown, PathAgeMs: 2000,
		LossPermille: bridge.LossUnknown, LossScope: bridge.LossScopeFirstHop, UpMs: 2000,
	}
	frameOf := func(kind byte, payload []byte) string {
		return hx(append(append([]byte{1, kind, u8(len(local))}, local...), payload...))
	}
	enc := func(ls ...bridge.Link) []byte {
		b, err := bridge.EncodeLinks(ls)
		must(err)
		return b
	}
	// entry is the encoding of one link alone, without its count.
	entry := func(l bridge.Link) []byte { return enc(l)[2:] }
	count := func(n int, entries ...[]byte) []byte {
		return append(binary.BigEndian.AppendUint16(nil, u16(n)), bytes.Join(entries, nil)...)
	}
	// withPQ patches the path and quality bytes, which follow the peer.
	withPQ := func(l bridge.Link, path, quality byte) []byte {
		e := entry(l)
		e[1+len(l.Peer)], e[2+len(l.Peer)] = path, quality
		return e
	}
	const desc = "Links (kind 20, Go → webview) : n u16 || n × Link ; "
	bad := func(id, why string, payload []byte) vector {
		return vector{ID: id, Status: "proposed", Enforce: "step-3", Desc: desc + why + " : refusé.", Decoder: "bridge_envelope", Input: frameOf(20, payload), Verdict: "reject"}
	}
	return []vector{
		{ID: "bridge-links", Status: "proposed", Enforce: "step-3", Desc: desc + "deux pairs triés, l'un direct avec ses mesures, l'autre par relais sans mesure (qualité 0 inconnue, rtt 0, perte 0xFFFF, portée firstHop).", Decoder: "bridge_envelope", Input: frameOf(20, enc(direct, relayed)), Verdict: "accept", Expect: map[string]any{"n": 2, "peers": []string{"peer-a", "peer-b"}}},
		bad("bridge-links-bad-unsorted", "pairs non triés", count(2, entry(relayed), entry(direct))),
		bad("bridge-links-bad-duplicate", "pair en double", count(2, entry(direct), entry(direct))),
		bad("bridge-links-bad-path", "chemin 4 hors domaine", count(1, withPQ(direct, 4, 2))),
		bad("bridge-links-bad-quality", "qualité 4 hors domaine", count(1, withPQ(direct, 2, 4))),
		bad("bridge-links-bad-count", "n = 1025 > 1024", count(1025)),
	}
}
