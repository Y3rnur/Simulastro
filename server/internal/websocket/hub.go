package websocket

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"time"

	pb "github.com/yernur/astrophysics_simulation/server/proto"

	"google.golang.org/protobuf/encoding/protojson"
)

type SpeedUpdateMsg struct {
	SessionID  string
	Multiplier float64
}

// Hub maintains the set of active clients and broadcasts messages to them
type Hub struct {
	clients       map[*Client]bool        // Registered active browser connections
	Broadcast     chan *pb.TelemetryFrame // Inbound frames from the gRPC stream loop
	Register      chan *Client            // Registration requests from the new browser tabs
	Unregister    chan *Client            // Unregistration requests when tabs close
	SpeedUpdates  chan SpeedUpdateMsg     // Speed updates from clients
	SceneClient   pb.SimulationServiceClient
	ControlClient pb.ControlServiceClient
}

// NewHub initializes our centralized communication matrix
func NewHub(sceneClient pb.SimulationServiceClient, controlClient pb.ControlServiceClient) *Hub {
	return &Hub{
		clients:       make(map[*Client]bool),
		Broadcast:     make(chan *pb.TelemetryFrame, 100), // Buffered to handle traffic bursts
		Register:      make(chan *Client),
		Unregister:    make(chan *Client),
		SpeedUpdates:  make(chan SpeedUpdateMsg, 16),
		SceneClient:   sceneClient,
		ControlClient: controlClient,
	}
}

func (h *Hub) Run() {
	log.Println("🌐 Central WebSocket Hub event-loop broker fully activated...")
	for {
		select {
		case client := <-h.Register:
			h.clients[client] = true
			log.Printf("🔌 New browser client connected. Active dashboard tabs: %d", len(h.clients))

		case client := <-h.Unregister:
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.Send)
				log.Printf("❌ Browser client disconnected. Remaining active tabs: %d", len(h.clients))

				if client.SessionID != "" && h.ControlClient != nil {
					go func(sid string) {
						ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
						defer cancel()
						_, err := h.ControlClient.Control(ctx, &pb.ControlRequest{
							SessionId: sid,
							Command:   pb.ControlRequest_DESTROY_SESSION,
						})
						if err != nil {
							log.Printf("⚠️ Failed to destroy C++ session %s: %v", sid, err)
						}
					}(client.SessionID)
				}
			}

		case frame := <-h.Broadcast:
			// Extract frame type from the C++ Protobuf message
			frameType := frame.GetFrameType()
			if frameType == "" {
				frameType = "SIM_STATE" // default fallback
			}

			liveEnvelope := struct {
				Type      string      `json:"type"`
				FrameType string      `json:"frame_type"`
				Payload   interface{} `json:"payload"`
			}{
				Type:      "LIVE",
				FrameType: frameType,
				Payload:   frame,
			}

			// Convert Protobuf TelemetryFrame to a JSON-friendly object
			b, err := protojson.Marshal(frame)
			if err != nil {
				log.Printf("⚠️ Failed to protojson-encode telemetry frame: %v", err)
				continue
			}

			var payloadObj interface{}
			if err := json.Unmarshal(b, &payloadObj); err != nil {
				log.Printf("⚠️ Failed to convert protojson bytes into object: %v", err)
				continue
			}

			liveEnvelope.Payload = payloadObj

			// Marshal the full envelope
			payload, err := json.Marshal(liveEnvelope)
			if err != nil {
				log.Printf("⚠️ Failed to marshal telemetry frame to JSON: %v", err)
				continue
			}

			// Distribute the payload out to specified single connected browser tab simultaneously
			for client := range h.clients {
				// multi-tenant isolation (only stream to the matching session)
				if client.SessionID != frame.GetSessionId() {
					continue
				}

				select {
				case client.Send <- payload:
				default:
					log.Printf("⚠️ Buffer full for a client, dropping frame %d", frame.FrameNumber)
					/*
						// if a client's individual buffer channel is choked, close it down to save server health
						close(client.Send)
						delete(h.clients, client)
					*/
				}
			}
		}
	}
}

// helper for generating random session ID value
func generateSessionID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "fallback-session-id"
	}
	return hex.EncodeToString(bytes)
}
