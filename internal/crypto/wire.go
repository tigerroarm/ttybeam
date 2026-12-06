package wire

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"

	"golang.org/x/crypto/hkdf"
)

const (
	FrameOutput         byte = 0x01
	FrameInput          byte = 0x02
	FrameDirectedOutput byte = 0x03

	ViewerIDEncodedBytes = 22
	MaxInputChunkBytes   = 64 * 1024
	MaxInputPayloadBytes = 96 * 1024

	nonceSize = 12
	tagSize   = 16
	keySize   = 32
	seqSize   = 8

	outputHeaderSize   = 1 + seqSize
	inputHeaderSize    = 1 + ViewerIDEncodedBytes + seqSize
	directedHeaderSize = 1 + ViewerIDEncodedBytes + seqSize

	infoOutput = "ttybeam/v1/output"
	infoInput  = "ttybeam/v1/input"
)

var (
	ErrShortFrame    = errors.New("ttybeam: encrypted frame is too short")
	ErrFrameType     = errors.New("ttybeam: unexpected frame type")
	ErrInputDisabled = errors.New("ttybeam: input is disabled for this session")
	ErrAuth          = errors.New("ttybeam: frame authentication failed")
	ErrViewerID      = errors.New("ttybeam: invalid viewer id")
	ErrPayloadSize   = errors.New("ttybeam: input chunk is too large")
)

func DeriveKey(secret, roomID, info string) ([]byte, error) {
	if secret == "" {
		return nil, errors.New("ttybeam: empty secret")
	}
	if roomID == "" {
		return nil, errors.New("ttybeam: empty room id")
	}

	reader := hkdf.New(sha256.New, []byte(secret), []byte(roomID), []byte(info))
	key := make([]byte, keySize)
	if _, err := io.ReadFull(reader, key); err != nil {
		return nil, fmt.Errorf("ttybeam: derive key: %w", err)
	}
	return key, nil
}

func OutputKey(secret, roomID string) ([]byte, error) {
	return DeriveKey(secret, roomID, infoOutput)
}

func InputKey(secret, roomID string) ([]byte, error) {
	return DeriveKey(secret, roomID, infoInput)
}

// OutputAAD binds a broadcast output frame to its room and global sequence.
// seq is encoded as unsigned decimal ASCII, matching the browser viewer.
func OutputAAD(roomID string, seq uint64) []byte {
	return []byte("ttybeam/v1/" + roomID + "/output/" + strconv.FormatUint(seq, 10))
}

// DirectedOutputAAD also binds the frame to the relay-assigned target viewer.
func DirectedOutputAAD(roomID, viewerID string, seq uint64) []byte {
	return []byte("ttybeam/v1/" + roomID + "/direct/" + viewerID + "/" + strconv.FormatUint(seq, 10))
}

// InputAAD binds input to one viewer connection and its per-connection sequence.
func InputAAD(roomID, viewerID string, seq uint64) []byte {
	return []byte("ttybeam/v1/" + roomID + "/input/" + viewerID + "/" + strconv.FormatUint(seq, 10))
}

// ValidViewerID accepts exactly the 16-byte random value encoded as unpadded
// base64url by the relay. It intentionally rejects empty, truncated, padded,
// and oversized identities.
func ValidViewerID(viewerID string) bool {
	if len(viewerID) != ViewerIDEncodedBytes {
		return false
	}
	for index := 0; index < len(viewerID); index++ {
		character := viewerID[index]
		if (character >= 'A' && character <= 'Z') ||
			(character >= 'a' && character <= 'z') ||
			(character >= '0' && character <= '9') ||
			character == '-' ||
			character == '_' {
			continue
		}
		return false
	}
	return true
}

type Codec struct {
	roomID    string
	outputKey []byte
	inputKey  []byte
}

// NewCodec creates output encryption always and input encryption only when an
// input secret is present. A read-only host can therefore never open input.
func NewCodec(outSecret, inSecret, roomID string) (*Codec, error) {
	outputKey, err := OutputKey(outSecret, roomID)
	if err != nil {
		return nil, err
	}
	codec := &Codec{roomID: roomID, outputKey: outputKey}
	if inSecret != "" {
		inputKey, err := InputKey(inSecret, roomID)
		if err != nil {
			return nil, err
		}
		codec.inputKey = inputKey
	}
	return codec, nil
}

func (c *Codec) InputEnabled() bool {
	return c != nil && len(c.inputKey) == keySize
}

func (c *Codec) SealOutput(seq uint64, plaintext []byte) ([]byte, error) {
	header := make([]byte, outputHeaderSize)
	header[0] = FrameOutput
	binary.BigEndian.PutUint64(header[1:], seq)
	return sealWithHeader(header, plaintext, c.outputKey, OutputAAD(c.roomID, seq))
}

func (c *Codec) OpenOutput(frame []byte) (uint64, []byte, error) {
	if len(frame) < outputHeaderSize+nonceSize+tagSize {
		return 0, nil, ErrShortFrame
	}
	if frame[0] != FrameOutput {
		return 0, nil, ErrFrameType
	}
	seq := binary.BigEndian.Uint64(frame[1:outputHeaderSize])
	plaintext, err := openWithHeader(frame, outputHeaderSize, c.outputKey, OutputAAD(c.roomID, seq))
	if err != nil {
		return 0, nil, err
	}
	return seq, plaintext, nil
}

func (c *Codec) SealDirectedOutput(viewerID string, seq uint64, plaintext []byte) ([]byte, error) {
	if !ValidViewerID(viewerID) {
		return nil, ErrViewerID
	}
	header := make([]byte, directedHeaderSize)
	header[0] = FrameDirectedOutput
	copy(header[1:1+ViewerIDEncodedBytes], viewerID)
	binary.BigEndian.PutUint64(header[1+ViewerIDEncodedBytes:], seq)
	return sealWithHeader(header, plaintext, c.outputKey, DirectedOutputAAD(c.roomID, viewerID, seq))
}

func (c *Codec) OpenDirectedOutput(frame []byte) (string, uint64, []byte, error) {
	if len(frame) < directedHeaderSize+nonceSize+tagSize {
		return "", 0, nil, ErrShortFrame
	}
	if frame[0] != FrameDirectedOutput {
		return "", 0, nil, ErrFrameType
	}
	viewerID := string(frame[1 : 1+ViewerIDEncodedBytes])
	if !ValidViewerID(viewerID) {
		return "", 0, nil, ErrViewerID
	}
	seq := binary.BigEndian.Uint64(frame[1+ViewerIDEncodedBytes : directedHeaderSize])
	plaintext, err := openWithHeader(
		frame,
		directedHeaderSize,
		c.outputKey,
		DirectedOutputAAD(c.roomID, viewerID, seq),
	)
	if err != nil {
		return "", 0, nil, err
	}
	return viewerID, seq, plaintext, nil
}

func (c *Codec) SealInput(viewerID string, seq uint64, plaintext []byte) ([]byte, error) {
	if !c.InputEnabled() {
		return nil, ErrInputDisabled
	}
	if !ValidViewerID(viewerID) {
		return nil, ErrViewerID
	}
	if len(plaintext) > MaxInputPayloadBytes {
		return nil, ErrPayloadSize
	}
	header := make([]byte, inputHeaderSize)
	header[0] = FrameInput
	copy(header[1:1+ViewerIDEncodedBytes], viewerID)
	binary.BigEndian.PutUint64(header[1+ViewerIDEncodedBytes:], seq)
	return sealWithHeader(header, plaintext, c.inputKey, InputAAD(c.roomID, viewerID, seq))
}

// InputViewerID parses only the routing header. Hosts use it to reject unknown
// viewers before attempting an authenticated decrypt.
func InputViewerID(frame []byte) (string, bool) {
	if len(frame) < inputHeaderSize+nonceSize+tagSize || frame[0] != FrameInput {
		return "", false
	}
	viewerID := string(frame[1 : 1+ViewerIDEncodedBytes])
	if !ValidViewerID(viewerID) {
		return "", false
	}
	return viewerID, true
}

func (c *Codec) OpenInput(frame []byte) (string, uint64, []byte, error) {
	if !c.InputEnabled() {
		return "", 0, nil, ErrInputDisabled
	}
	viewerID, ok := InputViewerID(frame)
	if !ok {
		if len(frame) < inputHeaderSize+nonceSize+tagSize {
			return "", 0, nil, ErrShortFrame
		}
		if frame[0] != FrameInput {
			return "", 0, nil, ErrFrameType
		}
		return "", 0, nil, ErrViewerID
	}
	seq := binary.BigEndian.Uint64(frame[1+ViewerIDEncodedBytes : inputHeaderSize])
	plaintext, err := openWithHeader(frame, inputHeaderSize, c.inputKey, InputAAD(c.roomID, viewerID, seq))
	if err != nil {
		return "", 0, nil, err
	}
	return viewerID, seq, plaintext, nil
}

func sealWithHeader(header, plaintext, key, aad []byte) ([]byte, error) {
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("ttybeam: generate nonce: %w", err)
	}

	frame := make([]byte, len(header)+nonceSize, len(header)+nonceSize+len(plaintext)+aead.Overhead())
	copy(frame, header)
	copy(frame[len(header):], nonce)
	frame = aead.Seal(frame, nonce, plaintext, aad)
	return frame, nil
}

func openWithHeader(frame []byte, headerSize int, key, aad []byte) ([]byte, error) {
	if len(frame) < headerSize+nonceSize+tagSize {
		return nil, ErrShortFrame
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := frame[headerSize : headerSize+nonceSize]
	plaintext, err := aead.Open(nil, nonce, frame[headerSize+nonceSize:], aad)
	if err != nil {
		return nil, ErrAuth
	}
	return plaintext, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("ttybeam: key must be %d bytes", keySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("ttybeam: create AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("ttybeam: create GCM: %w", err)
	}
	return aead, nil
}
