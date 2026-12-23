package checks

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"strings"

	"ncm/internal/database"
)

// MQTT 3.1.1 single-probe implementation: clean session, QoS 0,
// unique topic, non-retained publication, and matching random payload.
// It deliberately implements only the packets required for this probe.
func mqttString(s string) []byte {
	b := make([]byte, 2, 2+len(s))
	binary.BigEndian.PutUint16(b, uint16(len(s)))
	return append(b, []byte(s)...)
}

func mqttPacket(w io.Writer, header byte, body []byte) error {
	if len(body) > 1<<20 {
		return fmt.Errorf("MQTT_PACKET_TOO_LARGE")
	}
	packet := []byte{header}
	n := len(body)
	for {
		b := byte(n % 128)
		n /= 128
		if n > 0 {
			b |= 0x80
		}
		packet = append(packet, b)
		if n == 0 {
			break
		}
	}
	packet = append(packet, body...)
	return writePacket(w, packet)
}

func readMQTTPacket(r io.Reader) (byte, []byte, error) {
	var first [1]byte
	if _, err := io.ReadFull(r, first[:]); err != nil {
		return 0, nil, err
	}
	n, mul := 0, 1
	for i := 0; i < 4; i++ {
		var b [1]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		n += int(b[0]&0x7f) * mul
		if b[0]&0x80 == 0 {
			if n > 1<<20 {
				return 0, nil, fmt.Errorf("MQTT_PACKET_TOO_LARGE")
			}
			body := make([]byte, n)
			_, err := io.ReadFull(r, body)
			return first[0], body, err
		}
		mul *= 128
	}
	return 0, nil, fmt.Errorf("invalid MQTT remaining length")
}

func checkMQTT(ctx context.Context, m database.Monitor, o options) error {
	var nonceBytes [10]byte
	if _, err := rand.Read(nonceBytes[:]); err != nil {
		return fmt.Errorf("MQTT_RANDOM_FAILED: %w", err)
	}
	nonce := hex.EncodeToString(nonceBytes[:])
	topic := strings.TrimRight(o.MQTTTopicPrefix, "/") + "/" + nonce
	payload := []byte("ncm-echo-" + nonce)

	flags := byte(0x02) // clean session
	clientID := "ncm" + nonce // 23 ASCII characters
	connectPayload := mqttString(clientID)
	if o.MQTTUsername != "" {
		flags |= 0x80
		connectPayload = append(connectPayload, mqttString(o.MQTTUsername)...)
	}
	if o.MQTTPasswordEnv != "" {
		password, ok := os.LookupEnv(o.MQTTPasswordEnv)
		if !ok || len(password) > 65535 {
			return fmt.Errorf("CONFIG: MQTT password environment variable not set or too long")
		}
		flags |= 0x40
		connectPayload = append(connectPayload, mqttString(password)...)
	}
	connect := append(mqttString("MQTT"), 4, flags, 0, 0) // version 3.1.1; keepalive 0
	connect = append(connect, connectPayload...)

	raw, closeConn, err := dial(ctx, "tcp", endpoint(m))
	if err != nil {
		return fmt.Errorf("MQTT_CONNECT_FAILED: %w", err)
	}
	defer closeConn()
	var c net.Conn = raw
	if o.MQTTTLS {
		cfg, err := makeTLSConfig(o, m.Host)
		if err != nil {
			return fmt.Errorf("CONFIG: %w", err)
		}
		tlsConn := tls.Client(raw, cfg)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("MQTT_TLS_FAILED: %w", err)
		}
		c = tlsConn
	}

	if err := mqttPacket(c, 0x10, connect); err != nil {
		return fmt.Errorf("MQTT_CONNECT_SEND_FAILED: %w", err)
	}
	h, body, err := readMQTTPacket(c)
	if err != nil {
		return fmt.Errorf("MQTT_CONNACK_FAILED: %w", err)
	}
	if h != 0x20 || len(body) != 2 || body[0] != 0 {
		return fmt.Errorf("MQTT_INVALID_CONNACK")
	}
	if body[1] != 0 {
		return fmt.Errorf("MQTT_CONNECTION_REFUSED: code %d", body[1])
	}
	// Packet ID 1; ask for QoS 0 subscription.
	sub := append([]byte{0, 1}, mqttString(topic)...)
	sub = append(sub, 0)
	if err := mqttPacket(c, 0x82, sub); err != nil {
		return fmt.Errorf("MQTT_SUBSCRIBE_FAILED: %w", err)
	}
	h, body, err = readMQTTPacket(c)
	if err != nil {
		return fmt.Errorf("MQTT_SUBACK_FAILED: %w", err)
	}
	if h != 0x90 || len(body) != 3 || body[0] != 0 || body[1] != 1 || body[2] != 0 {
		return fmt.Errorf("MQTT_SUBSCRIPTION_REJECTED")
	}
	// QoS 0, retain = false. Receiving our unique nonce proves broker round-trip.
	msg := append(mqttString(topic), payload...)
	if err := mqttPacket(c, 0x30, msg); err != nil {
		return fmt.Errorf("MQTT_PUBLISH_FAILED: %w", err)
	}
	for {
		h, body, err = readMQTTPacket(c)
		if err != nil {
			return fmt.Errorf("MQTT_RECEIVE_FAILED: %w", err)
		}
		if h>>4 != 3 || h&0x06 != 0 || h&0x01 != 0 || len(body) < 2 {
			continue
		}
		topicLen := int(binary.BigEndian.Uint16(body[:2]))
		if topicLen > len(body)-2 {
			return fmt.Errorf("MQTT_INVALID_PUBLISH")
		}
		if string(body[2:2+topicLen]) == topic && bytes.Equal(body[2+topicLen:], payload) {
			_ = mqttPacket(c, 0xe0, nil)
			return nil
		}
	}
}
