// SPDX-License-Identifier: MPL-2.0

package protocol

import "time"

// Version is the reference module release version.
const Version = "0.1.0"

const (
	// MaxConnectionsPerPeer is the maximum number of simultaneous connections with one member, during a passage:
	// circuit, direct, a superseded connection awaiting its P-15 proof, a crossed dial (§16, connections row; RF-6).
	MaxConnectionsPerPeer = 4
	// MemberShareConnections is the number of member connections reserved for each member (§16, connections row;
	// RF-6): a third or fourth connection comes only from what no member's share holds.
	MemberShareConnections = 2
	// MaxMemberConnections is the maximum number of member connections, in either direction (§16, connections row).
	MaxMemberConnections = 128
	// MaxConnectedMembers is the number of members the connection totals are sized for (§16, connections row).
	MaxConnectedMembers = 64
	// ConnectionsPerRelay is the number of connections kept for each configured relay (§16, connections row).
	ConnectionsPerRelay = 2
	// MaxRelays is the maximum number of configured relays (§16, connections row).
	MaxRelays = 4
	// MaxNodeConnections is libp2p's system and per-direction connection limit: member connections, the relays'
	// connections and the pending ones, so that it never binds first (§16, connections row; RF-6).
	MaxNodeConnections = MaxMemberConnections + MaxRelays*ConnectionsPerRelay + MaxPending
	// MaxPendingPerRelay is the maximum number of unverified connections charged to one relay origin, named by the
	// relay's authenticated PeerID (§16, unverified connections row; RF-1, RF-3).
	MaxPendingPerRelay = 16
	// MaxPendingPerIP is the maximum number of unverified connections charged to one IPv4 /32 or IPv6 /56 origin
	// (§16, unverified connections row; RF-3).
	MaxPendingPerIP = 8
	// PendingIPv4PrefixBits is the prefix length of an IPv4 origin (§16, unverified connections row; RF-1).
	PendingIPv4PrefixBits = 32
	// PendingIPv6PrefixBits is the prefix length of an IPv6 origin (§16, unverified connections row; RF-1).
	PendingIPv6PrefixBits = 56
	// PendingIPv6WidePrefixBits is the prefix length of the wider IPv6 count (§16, unverified connections row).
	PendingIPv6WidePrefixBits = 48
	// MaxPendingPerIPv6WidePrefix is the maximum number of unverified connections per IPv6 /48 (§16, unverified
	// connections row).
	MaxPendingPerIPv6WidePrefix = 64
	// MaxPending is the maximum number of unverified connections in all (§16, unverified connections row; RF-3).
	MaxPending = 48
	// PendingDeadline is how long an unverified connection holds its place at most (§16, unverified connections
	// row; RF-4).
	PendingDeadline = 15 * time.Second
	// AdmissionBurst is the size of each origin's admission bucket (§16, unverified connections row; RF-5).
	AdmissionBurst = 16
	// AdmissionRefill is the period after which an origin's bucket gets one token back (§16, unverified connections
	// row; RF-5).
	AdmissionRefill = 5 * time.Second
	// RelayMaxCircuitsPerPeer is the maximum number of circuits per peer at an inkwell relay, 64 × 2 (§16, relay
	// circuits row; RF-7).
	RelayMaxCircuitsPerPeer = 128
	// RelayMaxReservations is the maximum number of reservations at an inkwell relay (§16, relay circuits row).
	RelayMaxReservations = 256
	// RelayReservationsPerIP is the maximum number of reservations per IP at an inkwell relay (§16, relay circuits
	// row; RF-7).
	RelayReservationsPerIP = 64
	// RelayConnectionsPerIP is the maximum number of unverified connections per IP at an inkwell relay (§16, relay
	// circuits row; RF-7).
	RelayConnectionsPerIP = 64
	// RelayServiceStreamsPerPeer is the maximum number of relay-service and hop/stop streams per peer and direction
	// at an inkwell relay (§16, relay circuits row; RF-7).
	RelayServiceStreamsPerPeer = 130
	// RelayServiceStreams is the maximum number of relay-service streams in all, two per circuit of a full mesh of
	// 64 members (§16, relay circuits row; RF-7).
	RelayServiceStreams = 8192
	// ControlStreams is the maximum number of CONTROL streams per peer and direction (§16, streams row).
	ControlStreams = 1
	// RepoStreams is the maximum number of REPO streams per peer and direction (§16, streams row).
	RepoStreams = 1
	// ClosingRepoStreams is the extra REPO stream allowed per peer and direction while one is closing (§16, streams row).
	ClosingRepoStreams = 1
	// PresenceStreams is the maximum number of PRESENCE streams per peer and direction (§16, streams row).
	PresenceStreams = 1
	// UnreadLargeStreams is the maximum number of unread LARGE streams per peer and direction (§16, streams row).
	UnreadLargeStreams = 1
	// BulkStreams is the maximum number of bulk streams per peer and direction (§16, streams row).
	BulkStreams = 1
	// LobbyStreams is the maximum number of lobby streams per peer and direction (§16, streams row).
	LobbyStreams = 4
	// MaxSyncFrame is the maximum size of a sync frame, in bytes (§16, sync frame row).
	MaxSyncFrame = 98304
	// SyncAckLen is the length of the sync session's acceptance ACK, in bytes (§16, sync ACK row; §8.7.2).
	SyncAckLen = 1
	// SupersedeProofLen is the payload of a liveness proof, in bytes: one /ipfs/ping/1.0.0 ping (§16, superseded
	// connection row; §8.7.4, rule P-15).
	SupersedeProofLen = 32
	// SyncInboundPlaces is how many inbound sync streams of one peer hold a place in its order (§16, inbound
	// sync streams row; §8.7.3, rule P-8).
	SyncInboundPlaces = 2
	// BulkInboundPlaces is how many inbound bulk streams of one peer hold a place in its order (§16, inbound stream
	// lifecycle row; §8.1, rule P-14).
	BulkInboundPlaces = 2
	// InboundLanes is the number of ordered inbound lanes, sync and bulk, whose streams share a QUIC connection's
	// credit (§16, inbound stream lifecycle row; §8.7.3, rule P-13).
	InboundLanes = 2
	// InboundProbeMax is how many bytes a waiting inbound stream may take by probing, in all (§16, inbound stream
	// lifecycle row; §8.7.3, rule P-11).
	InboundProbeMax = 256
	// SyncBusyCode is the stream error code of a refusal for capacity (§16, inbound sync streams row; §8.7.4):
	// go-libp2p's StreamResourceLimitExceeded.
	SyncBusyCode = 0x1002
	// SyncNotMemberCode is the stream error code of a refusal for membership (§8.7.3 step 2, §8.7.4 « Trois sortes de
	// refus »): the peer's key passed, and it is not a member. It lies above the range libp2p reserves (0 to 0xFFFF).
	SyncNotMemberCode = 0x494B0001
	// MaxBulkFrame is the maximum size of a bulk frame, in bytes (§16, bulk frame row).
	MaxBulkFrame = 1065005
	// MaxLobbyRequest is the maximum size of a lobby request, in bytes (§16, lobby row).
	MaxLobbyRequest = 4096
	// LobbyRequestTimeout is the time allowed to receive a lobby request (§16, lobby row).
	LobbyRequestTimeout = 10 * time.Second
	// LobbyProcessingTimeout is the time allowed to process a lobby request (§16, lobby row).
	LobbyProcessingTimeout = 3 * time.Minute
	// LobbyDecisionTimeout is D_dec: a decision that has not signed this long after its request was read (an Ask:
	// after its acceptance) no longer signs and answers Failed (§16, lobby row; §8.2.1, rule IV-3).
	LobbyDecisionTimeout = 10 * time.Second
	// LobbyAskTimeout is T_ask: how long a stranger's Ask waits for a person's answer (§16, lobby row; rule IV-4).
	LobbyAskTimeout = 2 * time.Minute
	// LobbyRetryAttempts is how many times a joiner sends one request, the first included (§16, lobby row; IV-5).
	LobbyRetryAttempts = 4
	// LobbyRetryDelay is the wait before the joiner's first retry, doubled before each next one: 2, 4 then 8 s (§16,
	// lobby row; rule IV-5).
	LobbyRetryDelay = 2 * time.Second
	// LobbyRedeemDeadline is a Redeem's start budget from its first send, and each attempt's own deadline from its
	// send (§16, lobby row; rules IV-5, IV-7).
	LobbyRedeemDeadline = 30 * time.Second
	// LobbyAskDeadline is an Ask's start budget and each attempt's deadline: T_ask + 30 s (§16, lobby row; IV-5, IV-7).
	LobbyAskDeadline = LobbyAskTimeout + LobbyRedeemDeadline
	// LobbyWelcomeObjectTimeout is D_obj: each object of a version 2 Welcome is written and read in full within this
	// time of the previous one, or of the header (§16, lobby version 2 row; §8.9.5).
	LobbyWelcomeObjectTimeout = 30 * time.Second
	// LobbyWelcomeFloorRate is F, in bytes per second: the body of a version 2 Welcome of total bytes ends within
	// LobbyWelcomeObjectTimeout + total / F of its header (§16, lobby version 2 row; §8.9.5).
	LobbyWelcomeFloorRate = 2048
	// LobbyWelcomeBudgetBytes is B, the capacity of a member's Welcome bucket (rule IV-8, version 2): one whole Welcome
	// (§16, lobby version 2 row; §8.9.5).
	LobbyWelcomeBudgetBytes = MaxWelcomeV2Bytes
	// LobbyWelcomeRefillRate is r, in bytes per second, at which a member's Welcome bucket refills (rule IV-8, version 2;
	// §16, lobby version 2 row; §8.9.5).
	LobbyWelcomeRefillRate = 128 << 10
	// MaxHello is the maximum size of a HELLO message, in bytes (§16, HELLO row).
	MaxHello = 1024
	// HelloTimeout is the time allowed to complete the HELLO exchange (§16, HELLO row).
	HelloTimeout = 10 * time.Second
	// LinkProofBytes is the size of a link proof with sigalg 2: version, sigalg, role, the ML-DSA-65 key and the
	// composite signature (§16, preuve de lien row; §8.8.1).
	LinkProofBytes = 3 + BoundKeyBytes + CompositeSignatureBytes
	// LinkProofTimeout is the time a connection has, once secured, to have the peer's link proof verified (§16,
	// preuve de lien row; §8.8.2).
	LinkProofTimeout = 10 * time.Second
	// RepoInputBytes is the maximum size of one peer's REPO input queue, in bytes (§16, REPO input queue row).
	RepoInputBytes = 4 << 20
	// RepoInputFrames is the maximum number of frames in one peer's REPO input queue (§16, REPO input queue row).
	RepoInputFrames = 1024
	// ControlInputBytes is the maximum size of one peer's CONTROL input queue, in bytes (§16, CONTROL input queue row).
	ControlInputBytes = 512 << 10
	// MaxPendingResets is the maximum number of cancelled streams awaiting RESET_STREAM, per session (§16, cancelled streams row).
	MaxPendingResets = 1
	// ResetTimeout is the time a cancelled stream may wait for RESET_STREAM (§16, cancelled streams row).
	ResetTimeout = 10 * time.Second
	// IndivisibleSlotBytes is the disk slot reserved per connected peer for one pending indivisible change, in bytes (§16, pending indivisible changes row).
	IndivisibleSlotBytes = 16 << 20
	// IndivisibleRanksPerPeer is the maximum number of waiting ranks per peer for pending indivisible changes (§16, pending indivisible changes row).
	IndivisibleRanksPerPeer = 64
	// IndivisibleDiskBytes is the global disk cap for pending indivisible changes, absent peers included, in bytes (§16, pending indivisible changes row).
	IndivisibleDiskBytes = 1 << 30
	// IndivisibleIndexHistoryBytes is the stored history, in bytes, per entry of the indivisible-change index (§16, indivisible-change index row).
	IndivisibleIndexHistoryBytes = 4 << 20
	// MaxIndivisibleBytes is the maximum size of an indivisible announcement, in bytes (§16, indivisible announcement row).
	MaxIndivisibleBytes = 16777216
	// MaxLargeBytes is the maximum size of a LARGE stream object, in bytes (§16, LARGE stream row).
	MaxLargeBytes = 4194304
	// MaxPresenceEntries is the maximum number of PRESENCE entries per peer (§16, PRESENCE row).
	MaxPresenceEntries = 16
	// ControlOutputBytes is the maximum size of one peer's CONTROL output queue, in bytes (§16, CONTROL output queue row).
	ControlOutputBytes = 1 << 20
	// SetCursorsPerPeerSet is the maximum number of SET cursors per (peer, set) pair (§16, SET cursors row).
	SetCursorsPerPeerSet = 1
	// SetCursorsPerPeriod is the number of new SET cursors allowed per ReconcilePeriod (§16, SET cursors row).
	SetCursorsPerPeriod = 2
	// ReconcilePeriod is the period over which new SET cursors are counted (§16, SET cursors row).
	ReconcilePeriod = 15 * time.Second
	// AttestWantSentPerPeriod is the maximum number of ATTEST_WANT requests sent per peer and period (§16, ATTEST_WANT row).
	AttestWantSentPerPeriod = 64
	// AttestWantServedPerPeriod is the maximum number of ATTEST_WANT requests served per peer and period, twice the
	// number a peer sends: the periods of two nodes are not aligned (§16, ATTEST_WANT row).
	AttestWantServedPerPeriod = 128
	// AttestWantTimeout is the time to wait for an ATTEST_WANT answer (§16, ATTEST_WANT row).
	AttestWantTimeout = 30 * time.Second
	// BridgeInlineBytes is the maximum size of one peer's repository output on the inline bridge path, in bytes (§16, repository output row).
	BridgeInlineBytes = 4 << 20
	// BridgeLargeObjects is the maximum number of objects on the LARGE bridge path per peer repository output (§16, repository output row).
	BridgeLargeObjects = 1
	// LargeAnnouncementsPerPeer is the maximum number of announced LARGE objects awaiting LARGE_REPLY per peer, sender side (§16, announced LARGE objects row).
	LargeAnnouncementsPerPeer = 1
	// LargeAnnouncementTimeout is the time an announced LARGE object may await LARGE_REPLY (§16, announced LARGE objects row).
	LargeAnnouncementTimeout = 10 * time.Minute
	// LargeReservationsPerPeer is the maximum number of reserved LARGE objects per peer, receiver side (§16, reserved LARGE objects row).
	LargeReservationsPerPeer = 1
	// MaxSessionsPerPeer is the maximum number of sessions per peer during a handover (§16, sessions row).
	MaxSessionsPerPeer = 2
	// QUICConnectionHeadroom is the headroom, in bytes, the QUIC connection window keeps above the stream window plus the initial stream window (§16, QUIC windows row).
	QUICConnectionHeadroom = 1 << 20
	// QUICMaxConnectionWindow is the maximum QUIC connection window, in bytes (§16, QUIC windows row).
	QUICMaxConnectionWindow = 15 << 20
	// QUICMaxStreamWindow is the maximum QUIC stream window, in bytes (§16, QUIC windows row).
	QUICMaxStreamWindow = 10 << 20
	// QUICInitialStreamWindow is the initial QUIC stream receive window the node sets, in bytes (§16, QUIC windows row;
	// §8.7.3, rule P-13).
	QUICInitialStreamWindow = 128 << 10
	// QUICInitialConnectionWindow is the initial QUIC connection receive window the node sets, in bytes (§16, QUIC
	// windows row; §8.7.3, rule P-13): the inbound streams not read of both ordered lanes cannot exhaust it before a
	// head (see the assertion below). It is reserved with the resource manager when the connection opens.
	QUICInitialConnectionWindow = 1 << 20
	// IgnorableFramesPerMinute is the maximum number of ignorable frames per peer and minute (§16, ignorable frames row).
	IgnorableFramesPerMinute = 256
	// IgnorableBytesPerMinute is the maximum size of ignorable frames per peer and minute, in bytes (§16, ignorable frames row).
	IgnorableBytesPerMinute = 256 << 10
	// LargeIdleTimeout is the time a reserved, read LARGE stream may go without a byte (§16, LARGE stream progress row).
	LargeIdleTimeout = 60 * time.Second
	// GenerationInitialBackoff is the initial per-peer backoff for generation commits and retries (§16, generation row).
	GenerationInitialBackoff = 2 * time.Second
	// GenerationMaxBackoff is the maximum per-peer backoff for generation commits and retries (§16, generation row).
	GenerationMaxBackoff = 60 * time.Second
	// GenerationBackoffMemory is how long the generation backoff state is remembered (§16, generation row).
	GenerationBackoffMemory = 10 * time.Minute
	// IncomingRepoStreamsPerPeriod is the maximum number of incoming REPO streams per peer within one initial backoff period (§16, generation row).
	IncomingRepoStreamsPerPeriod = 2
	// MaxGeneration is the maximum generation number, 2^32 - 1 (§16, generation row).
	MaxGeneration = 4294967295
	// BulkRequestsPerPeerHash is the maximum number of bulk requests per (peer, hash), requester side (§16, bulk requester row).
	BulkRequestsPerPeerHash = 1
	// BulkRequestsPerPeer is the maximum number of bulk requests per peer, requester side (§16, bulk requester row).
	BulkRequestsPerPeer = 2
	// BulkIdleTimeout is the time a bulk request may go without a byte, requester side (§16, bulk requester row).
	BulkIdleTimeout = 30 * time.Second
	// BulkRangeFailures is the maximum number of failures per range, requester side (§16, bulk requester row).
	BulkRangeFailures = 3
	// BulkConsecutiveBusy is the maximum number of consecutive BUSY answers, requester side (§16, bulk requester row).
	BulkConsecutiveBusy = 5
	// BulkServesPerPeer is the maximum number of bulk serves per peer, server side (§16, bulk server row).
	BulkServesPerPeer = 2
	// BulkMinGlobalServes is the floor of the total number of bulk serves, max(BulkMinGlobalServes, BulkGlobalServesPerPeer*n) (§16, bulk server row).
	BulkMinGlobalServes = 8
	// BulkGlobalServesPerPeer is the per-peer factor of the total number of bulk serves for n peers (§16, bulk server row).
	BulkGlobalServesPerPeer = 2
	// BulkBusyPerMinute is the maximum number of BUSY answers per peer and minute, server side (§16, bulk server row).
	BulkBusyPerMinute = 32
	// BulkFaultsBeforeBan is the number of faults after which a peer is banned from bulk serving (§16, bulk server row).
	BulkFaultsBeforeBan = 3
	// BulkBanDuration is the duration of the bulk-serving ban (§16, bulk server row).
	BulkBanDuration = 10 * time.Minute
	// ConcurrentBlobTransfers is the maximum number of concurrent blob transfers (§16, blob transfers row).
	ConcurrentBlobTransfers = 4
	// ReconnectInitialBackoff is the initial wait after a connection reset (§16, reset connection row).
	ReconnectInitialBackoff = 2 * time.Second
	// ReconnectMaxBackoff is the maximum wait after a connection reset (§16, reset connection row).
	ReconnectMaxBackoff = 60 * time.Second
	// ReconnectBackoffMemory is how long the reconnection backoff state is remembered (§16, reset connection row).
	ReconnectBackoffMemory = 10 * time.Minute
	// MaxMemberOps is the maximum number of operations in a sealed member list (§16, member list row).
	MaxMemberOps = 1024
	// MaxHaveHeads is the maximum number of heads in a member list `have` (§16, member list row).
	MaxHaveHeads = 256
	// MaxParentPendingObjects is the maximum number of objects awaiting their parents (§16, objects awaiting parents row).
	MaxParentPendingObjects = 256
	// ParentPendingPeriods is the number of periods an object may await its parents (§16, objects awaiting parents row).
	ParentPendingPeriods = 2
	// MaxDecisions is the maximum number of entries in the decision log (§16, decision log row).
	MaxDecisions = 8192
	// MaxDecisionsPerAuthor is the maximum number of decision log entries per author (§16, decision log row).
	MaxDecisionsPerAuthor = 1024
	// AnnouncementQuotaSlack is the number of announcements per author allowed above the quota Q* (§16, announcements row).
	AnnouncementQuotaSlack = 2
	// PendingAnnouncementsPerAuthor is the maximum number of announcements per author awaiting L2 (§16, announcements row).
	PendingAnnouncementsPerAuthor = 4
	// EvidencePerKeyEpoch is the maximum number of pieces of evidence per (key, epoch) (§16, evidence row).
	EvidencePerKeyEpoch = 1
	// EvidencePerKey is the maximum number of pieces of evidence per key (§16, evidence row).
	EvidencePerKey = 4
	// MaxDecisionBytes is the maximum encoded size of one decision, in bytes (§16, trust row).
	MaxDecisionBytes = 8192
	// MaxAcknowledgmentBytes is the maximum encoded size of one acknowledgment, in bytes (§16, trust row).
	MaxAcknowledgmentBytes = 8192
	// MaxAnnouncementBytes is the maximum encoded size of one announcement, in bytes (§16, trust row).
	MaxAnnouncementBytes = 4096
	// MaxParents is the maximum number of parents of one operation (§16, trust row).
	MaxParents = 64
	// MaxHeads is the maximum number of heads in one message (§16, trust row).
	MaxHeads = 64
	// MaxEntries is the maximum number of entries in one message (§16, trust row).
	MaxEntries = 96
	// MaxOpV3Bytes is the maximum encoded size of one trust operation of version 3, in bytes (§16, op v3 row; §4.11.1).
	MaxOpV3Bytes = 16384
	// MaxAttestationV2Bytes is the maximum encoded size of one attestation of version 2, in bytes (§16, op v3 row;
	// §4.12).
	MaxAttestationV2Bytes = 8192
	// CompositeSignatureBytes is the size of a sigalg 2 signature, ML-DSA-65 (3309) then Ed25519 (64), RFC 10073
	// (§16, op v3 row; §3.5).
	CompositeSignatureBytes = 3373
	// BoundKeyBytes is the size of the ML-DSA-65 public key bound to an Ed25519 identity by its admission (§16, op v3
	// row; §4.11.2).
	BoundKeyBytes = 1952
	// MaxWelcomeV2Bytes bounds a whole lobby Welcome of version 2: the full hybrid list (§16, op v3 row; §4.11.7).
	MaxWelcomeV2Bytes = 16 << 20
	// MaxWelcomeV2ObjectBytes bounds one object of a version 2 Welcome, read and verified one by one (§16, op v3 row;
	// §4.11.7).
	MaxWelcomeV2ObjectBytes = 16384
	// AttestationDistinctHeads is the maximum number of distinct heads kept per (document, signer) before eviction by lowest seq (§16, kept attestations row).
	AttestationDistinctHeads = 256
	// AttestationKeys is the minimum total number of (document, signer) keys of kept attestations (§16, kept attestations row).
	AttestationKeys = 65536
	// AttestationBytes is the minimum total size of kept attestations, in bytes (§16, kept attestations row).
	AttestationBytes = 64 << 20
	// UnknownSignerPendingPeriods is the number of periods an attestation may await its signer (§16, attestations awaiting signer row).
	UnknownSignerPendingPeriods = 2
	// HistoryRequestInterval is the minimum interval between history-request messages per (peer, document) (§16, noted refusals row).
	HistoryRequestInterval = 60 * time.Second
	// MaxTicketCharacters is the maximum length of a ticket, in characters (§16, ticket row).
	MaxTicketCharacters = 1024
	// TicketLifetime is the validity duration of a ticket (§16, ticket row).
	TicketLifetime = 15 * time.Minute
	// InviteCodeSetup is how long the host waits for its code from the rendezvous server (§16, invitation v2 row).
	InviteCodeSetup = 8 * time.Second
	// InviteFetchTimeout is how long the joiner waits for the ticket after typing the code (§16, invitation v2 row).
	InviteFetchTimeout = 30 * time.Second
	// MaxInvitePakeBody bounds the body of the pake phase, in hex characters (§16, invitation v2 row).
	MaxInvitePakeBody = 256
	// MaxInviteVersionBody bounds the body of the version phase, in hex characters (§16, invitation v2 row).
	MaxInviteVersionBody = 2 * (40 + 1024)
	// InviteJoinerKeyBody is the exact body of the joiner's phase "0" (Key), in hex characters (§16, invitation v2 row).
	InviteJoinerKeyBody = 2 * (40 + 1217)
	// InviteSealedBody is the exact body of the host's phase "0" (Sealed), in hex characters (§16, invitation v2 row).
	InviteSealedBody = 2 * (40 + 2161)
	// InvitePeerSilence is how long the host waits for the joiner after its pake, and after Sealed (§16, invitation v2 row).
	InvitePeerSilence = 30 * time.Second
	// MaxRendezvousFrame bounds one WebSocket frame from the rendezvous server, in bytes (§16, invitation v2 row).
	MaxRendezvousFrame = 8192
	// MaxRendezvousFrames is the number of frames read from the rendezvous server in one exchange at most (§16, invitation v2 row).
	MaxRendezvousFrames = 64
	// MaxRendezvousBytes is the number of bytes read from the rendezvous server in one exchange at most (§16, invitation v2 row).
	MaxRendezvousBytes = 64 << 10
	// MaxInviteEndBody bounds the body of the joiner's phase "1" (Done or Abort), in hex characters (§16, invitation v2 row).
	MaxInviteEndBody = 2 * (40 + 2)
	// MaxInviteMessages is the number of mailbox messages read in one exchange at most (§16, invitation v2 row).
	MaxInviteMessages = 8
	// CBORMaxDepth is the maximum nesting depth of the CBOR profile (§16, CBOR profile row).
	CBORMaxDepth = 8
	// CBORMaxItems is the maximum number of items in one CBOR value (§16, CBOR profile row).
	CBORMaxItems = 4096
	// CBORMaxMap is the maximum number of entries of a CBOR map (§16, CBOR profile row).
	CBORMaxMap = 64
	// CBORMaxArray is the maximum number of elements of a CBOR array (§16, CBOR profile row).
	CBORMaxArray = 256
	// MaxExactInteger is the largest integer the CBOR profile accepts, 2^53 - 1 (§16, CBOR profile row).
	MaxExactInteger = 9007199254740991
	// MaxHandshakeBytes is the maximum size of a handshake message, in bytes (§16, handshake row).
	MaxHandshakeBytes = 1024
	// HandshakeBurst is the number of `arrive` messages accepted before rate limiting (§16, handshake row).
	HandshakeBurst = 3
	// HandshakeInterval is the interval between `arrive` messages once the burst is spent (§16, handshake row).
	HandshakeInterval = 20 * time.Second
	// MaxPeerIDBytes is the maximum length of a PeerID, in bytes (§16, identifiers row).
	MaxPeerIDBytes = 64
	// MaxDocumentIDBytes is the maximum length of a DocumentId, in bytes (§16, identifiers row).
	MaxDocumentIDBytes = 64
	// DocumentIDPayloadBytes is the size of the id a document URL encodes, in bytes (§9.2.4 DU-1; §16, identifiers row).
	DocumentIDPayloadBytes = 16
	// MinDocumentURLBytes is the minimum length of a document URL, in bytes (§9.2.4 DU-1; §16, identifiers row).
	MinDocumentURLBytes = 31
	// MaxDocumentURLBytes is the maximum length of a document URL, in bytes (§9.2.4 DU-1; §16, identifiers row).
	MaxDocumentURLBytes = 38
	// MaxNodeURLBytes is the maximum length of a node or variant URL, heads included, in bytes (§9.2.4 DU-2; §16,
	// identifiers row).
	MaxNodeURLBytes = 160
	// MaxEphemeralBytes is the maximum size of ephemeral `data`, in bytes (§16, ephemeral row).
	MaxEphemeralBytes = 1024
	// EphemeralBurst is the ephemeral message burst size (§16, ephemeral row).
	EphemeralBurst = 128
	// EphemeralPerSecond is the sustained ephemeral message rate, per second (§16, ephemeral row).
	EphemeralPerSecond = 64
	// DocumentPendingMessages is the maximum number of messages held per document that is not ready (§16, document not ready row).
	DocumentPendingMessages = 4
	// DocumentPendingBytesPerPeer is the maximum size of messages held per peer for documents not ready, in bytes (§16, document not ready row).
	DocumentPendingBytesPerPeer = 8 << 20
	// CoveragePendingMessages is the maximum number of messages awaiting coverage per document and peer (§16, awaiting coverage row).
	CoveragePendingMessages = 4
	// CoveragePendingBytesPerPeer is the maximum size of messages awaiting coverage per peer, in bytes (§16, awaiting coverage row).
	CoveragePendingBytesPerPeer = 8 << 20
	// CoveragePendingTimeout is the time a message may await coverage (§16, awaiting coverage row).
	CoveragePendingTimeout = 30 * time.Second
	// AuthorPendingMessages is the maximum number of messages awaiting an author tuple, per author (§16, awaiting author tuple row).
	AuthorPendingMessages = 4
	// AuthorPendingTimeout is the time a message may await an author tuple (§16, awaiting author tuple row).
	AuthorPendingTimeout = 30 * time.Second
	// CoverageHeads is the maximum number of heads per (document, signer) in coverage (§16, coverage row).
	CoverageHeads = 256
	// CoverageDocumentsPerSigner is the maximum number of documents per signer in coverage (§16, coverage row).
	CoverageDocumentsPerSigner = 1024
	// CoverageDocuments is the maximum total number of documents in coverage (§16, coverage row).
	CoverageDocuments = 10000
	// MaxChangeOperations is the maximum number of operations in one change (§16, guard row).
	MaxChangeOperations = 65536
	// MaxDecompressedChangeBytes is the maximum decompressed size of one change, in bytes (§16, guard row).
	MaxDecompressedChangeBytes = 16 << 20
	// GuardWorkerBytes is the memory cap of the guard Worker, in bytes (§16, guard row).
	GuardWorkerBytes = 256 << 20
	// PendingCreditMessagesPerDocument is the maximum number of messages awaiting credit per (peer, document) in a peer's output queue (§16, peer output queue row).
	PendingCreditMessagesPerDocument = 1
	// InitialSyncDocumentsPerPeer is the maximum number of documents in initial synchronization per peer (§16, peer output queue row).
	InitialSyncDocumentsPerPeer = 64
	// RepoOutputBytesPerPeer is the maximum size of one peer's REPO output queue, in bytes (§16, peer output queue row).
	RepoOutputBytesPerPeer = 16 << 20
	// MaxNetEnvelopeBytes is the maximum size of a `net` envelope, in bytes (§16, `net` envelope row).
	MaxNetEnvelopeBytes = 64 << 20
	// StoreLanes is the number of `store` lanes (§16, `store` row).
	StoreLanes = 1026
	// MaxStorePageBytes is the maximum size of a `store` page, in bytes (§16, `store` row).
	MaxStorePageBytes = 1 << 20
	// MaxStoreValueBytes is the maximum size of a `store` value, in bytes (§16, `store` row).
	MaxStoreValueBytes = 32 << 20
	// MaxStoreKeyComponents is the maximum number of components of a `store` key (§16, `store` row).
	MaxStoreKeyComponents = 4
	// MaxStoreKeyComponentBytes is the maximum size of one `store` key component, in bytes (§16, `store` row).
	MaxStoreKeyComponentBytes = 128
	// MaxPreviewRequestBytes is the maximum size of a `preview` request, in bytes (§16, `preview` row).
	MaxPreviewRequestBytes = 1 << 10
	// MaxPreviewPages is the maximum number of pages of a `preview` (§16, `preview` row).
	MaxPreviewPages = 40
	// MaxPreviewFrameBytes is the maximum size of a `preview` frame, in bytes (§16, `preview` row).
	MaxPreviewFrameBytes = 48 << 20
	// MaxPresentFrameBytes is the maximum size of a `present` frame, in bytes (§16, `present` row).
	MaxPresentFrameBytes = 8 << 20
	// MaxPresentWindows is the maximum number of `present` windows (§16, `present` row).
	MaxPresentWindows = 6
	// PresentFramesPerWindow is the maximum number of `present` frames per window (§16, `present` row).
	PresentFramesPerWindow = 256
	// PresentBytesPerWindow is the maximum size of `present` frames per window, in bytes (§16, `present` row).
	PresentBytesPerWindow = 32 << 20
)

// Bounds and timers of the link probe, /inkwell/linkprobe/1.0.0 (§16, link probe row; §8.5.7).
const (
	// LinkProbeMaxLen is the largest len of a link probe message, type byte included (§8.5.4).
	LinkProbeMaxLen = 64
	// LinkProbeMaxBuffered is the most bytes a reader keeps of an incomplete message (§8.5.4).
	LinkProbeMaxBuffered = 65
	// LinkProbeInboundStreamsPerPeer is the resource-manager limit of inbound probe streams per peer: 2 connections × (1 + 1 closing) (§16.1).
	LinkProbeInboundStreamsPerPeer = 4
	// LinkProbeOutboundStreamsPerPeer is the resource-manager limit of outbound probe streams per peer: 2 connections × 1 (§16.1).
	LinkProbeOutboundStreamsPerPeer = 2
	// LinkProbeInterval is the prober's interval between two PROBEs (§8.5.5).
	LinkProbeInterval = time.Second
	// LinkProbeMinSpacing is the shortest time between two PROBEs of a connection (§8.5.5).
	LinkProbeMinSpacing = 500 * time.Millisecond
	// LinkProbeSeqSlack is the margin of the responder's bound seq <= elapsed / MinSpacing + slack (§8.5.6).
	LinkProbeSeqSlack = 2
	// LinkProbeSeqDropMax is how far above that bound a PROBE is dropped without fault; beyond, a violation (§8.5.6): NegotiationTimeout / MinSpacing.
	LinkProbeSeqDropMax = 20
	// LinkProbeSeqSkew sets the margin of that bound against the rates of the two clocks: the elapsed time counts 1 + 1/64 (§8.5.6).
	LinkProbeSeqSkew = 64
	// LinkProbeClosingMaxBytes is the most bytes the prober reads and discards after its FIN before it resets the stream (§8.5.3).
	LinkProbeClosingMaxBytes = 1024
	// LinkProbeMaxOutstanding is the number of PROBEs waiting for their ECHO (§8.5.5).
	LinkProbeMaxOutstanding = 8
	// LinkProbeMaxSamples is the number of accepted samples kept per connection (§8.5.5).
	LinkProbeMaxSamples = 64
	// LinkProbeWindow is the span of the loss figure (§8.5.5; transport.LossWindow).
	LinkProbeWindow = 30 * time.Second
	// LinkProbeMinSpan is the least time between the two samples of a figure (§8.5.5, ADR 0036 « Levels »).
	LinkProbeMinSpan = 15 * time.Second
	// LinkProbeMinPackets is the number of packets sent in the window under which the figure is unknown (§8.5.5, ADR 0036 « Levels »).
	LinkProbeMinPackets = 200
	// LinkProbeCredit is the responder's largest echo credit, per connection (§8.5.6).
	LinkProbeCredit = 1500 * time.Millisecond
	// LinkProbeCreditPerEcho is the credit one ECHO costs the responder (§8.5.6).
	LinkProbeCreditPerEcho = 500 * time.Millisecond
	// LinkProbeBackoff is the wait before a new probe stream after one ended, and the responder's refusal after a violation (§8.5.5, §8.5.6).
	LinkProbeBackoff = 60 * time.Second
	// LinkProbeReopenGap is the responder's refusal of a new inbound stream after the previous one ended, whatever ended it (§8.5.6).
	LinkProbeReopenGap = 30 * time.Second
	// LinkProbeNegotiationTimeout bounds the outbound negotiation (§8.5.5).
	LinkProbeNegotiationTimeout = 10 * time.Second
	// SyncAckTimeout bounds opening a sync stream and reading its ACK together, counted from the
	// open, and the responder's write of the ACK (§16, sync ACK row; §8.7.4).
	SyncAckTimeout = 15 * time.Second
	// SupersedeProofWindow is how long an older connection to a peer has to answer its liveness proof once a newer
	// one registers (§16, superseded connection row; §8.7.4, rule P-15): twice the round trip from which a link is
	// poor (§8.5.7).
	SupersedeProofWindow = 5 * time.Second
	// SyncBusyRetryMin is the opener's first wait after a refusal for capacity, doubled at each one
	// (§16, inbound sync streams row; §8.7.4).
	SyncBusyRetryMin = 50 * time.Millisecond
	// SyncBusyRetryMax caps that wait (§16, inbound sync streams row).
	SyncBusyRetryMax = time.Second
	// SyncReorderWait bounds how long an inbound sync stream waits for its turn before it is read anyway
	// (§16, inbound sync streams row; §8.7.3, rule P-9).
	SyncReorderWait = time.Minute
	// InboundProbeEvery bounds the time between the starts of two probe reads of a waiting inbound stream, and so
	// how late it sees a reset, its turn or its peer's announcement (§16, inbound stream lifecycle row; §8.7.3,
	// rule P-11).
	InboundProbeEvery = 250 * time.Millisecond
	// LinkProbeDefaultMaxAckDelay is the max_ack_delay used when the QUIC stack does not expose the peer's (§8.5.5): quic-go advertises 26 ms (MaxAckDelayInclGranularity), above RFC 9000's 25 ms default.
	LinkProbeDefaultMaxAckDelay = 26 * time.Millisecond
)

// The quality levels of a link (§8.5.5 step 6, ADR 0036 « Levels »): each boundary has a midpoint
// (the first level after « unknown »), a rise threshold (a lower level rises at or above it) and a
// fall threshold (an upper level falls back below it). Loss in permille, round trip as a duration.
const (
	LinkProbeLossFairDown = 5   // fair falls back to good below 0.5 %
	LinkProbeLossFair     = 10  // good|fair boundary: 1 %
	LinkProbeLossFairUp   = 25  // good rises to fair at 2.5 %
	LinkProbeLossPoorDown = 50  // poor falls back to fair below 5 %
	LinkProbeLossPoor     = 100 // fair|poor boundary: 10 %
	LinkProbeLossPoorUp   = 150 // fair rises to poor at 15 %

	LinkProbeRTTFairDown = 400 * time.Millisecond
	LinkProbeRTTFair     = 500 * time.Millisecond
	LinkProbeRTTFairUp   = 625 * time.Millisecond
	LinkProbeRTTPoorDown = 1600 * time.Millisecond
	LinkProbeRTTPoor     = 2 * time.Second
	LinkProbeRTTPoorUp   = 2500 * time.Millisecond
)

// Rule P-13 (§8.7.3, §16 QUIC windows row): (places × lanes + 1) × the initial stream window ≤ (1 − 1/4) × the
// initial connection window, 1/4 being quic-go's window-update threshold; and a waiting stream probing one byte per
// InboundProbeEvery for SyncReorderWait stays within InboundProbeMax. Either fails to compile once broken.
const (
	_ = uint(3*QUICInitialConnectionWindow/4 - (SyncInboundPlaces*InboundLanes+1)*QUICInitialStreamWindow)
	_ = uint(InboundProbeMax - 1 - SyncReorderWait/InboundProbeEvery)
)

// Rule P-15 (§8.7.4): T_vie is exactly twice the round trip from which a link rises to poor (§8.5.7). Either
// direction fails to compile once broken.
const (
	_ = uint(SupersedeProofWindow - 2*LinkProbeRTTPoorUp)
	_ = uint(2*LinkProbeRTTPoorUp - SupersedeProofWindow)
)
