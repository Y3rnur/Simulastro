package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	db "github.com/yernur/astrophysics_simulation/server/db"
	"github.com/yernur/astrophysics_simulation/server/internal/auth"
	"github.com/yernur/astrophysics_simulation/server/internal/cache"
	dbqueries "github.com/yernur/astrophysics_simulation/server/internal/db"
	"github.com/yernur/astrophysics_simulation/server/internal/websocket"
	pb "github.com/yernur/astrophysics_simulation/server/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// gRPC server interface (also maintains reference to concurrent-safe cache instance and active WebSocket broadcast hub)
type simulationServer struct {
	pb.UnimplementedSimulationServiceServer
	pb.UnimplementedSpeedServiceServer

	cacheManager *cache.SessionCacheManager
	wsHub        *websocket.Hub
}

func (s *simulationServer) UpdateSpeed(ctx context.Context, req *pb.SpeedRequest) (*pb.SpeedResponse, error) {
	log.Printf("🚀 [Go gRPC Server] Received speed update request for Session: %s -> %.1fx", req.SessionId, req.Multiplier)

	return &pb.SpeedResponse{
		Ok:      true,
		Message: "Speed update received by Go proxy",
	}, nil
}

// StreamTelemetry implements the client-to-server streaming RPC method
func (s *simulationServer) StreamTelemetry(stream pb.SimulationService_StreamTelemetryServer) error {
	fmt.Println("\n Incoming telemetry stream initialized from C++ Engine...")

	for {
		// reading the frame from stream
		frame, err := stream.Recv()

		if err == io.EOF {
			fmt.Printf("\n🏁 C++ Engine finished streaming!\n")
			response := &pb.SimulationResponse{
				Success:    true,
				SimMessage: "Data bridge stable. All frames safely captured by Go Hub Cache!",
			}

			// sending acknowledgement back to C++ and close the RPC call session
			return stream.SendAndClose(response)
		}

		if err != nil {
			log.Printf("❌ Critical error reading from telemetry stream: %v", err)
			return err
		}

		// extract session ID
		sessionID := frame.SessionId
		if sessionID == "" {
			sessionID = "default-session"
		}

		// initialize private cache
		sessionCache := s.cacheManager.GetOrCreate(sessionID)
		sessionCache.Push(frame)

		s.wsHub.Broadcast <- frame // throw the frame into the Hub's broadcast channel

		fmt.Printf("📦 [Cached & Broadcasted Frame %d] Timestamp: %.3fs | Contains %d Celestial Bodies\n", frame.FrameNumber, frame.Timestamp, len(frame.Bodies))
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func main() {
	fmt.Println("Initializing Go Command Server...")

	// Database connection setup
	ctx := context.Background()
	dbConnString := getEnv("DB_URL", "postgres://postgres:some_strong_password@localhost:5432/astrophysics_db?sslmode=disable")

	dbPool, err := pgxpool.New(ctx, dbConnString)
	if err != nil {
		log.Fatalf("❌ Unable to connect to database: %v", err)
	}
	defer dbPool.Close()

	for i := 1; i <= 5; i++ {
		if err = dbPool.Ping(ctx); err == nil {
			fmt.Println("📦 Successfully connected to PostgreSQL database pool!")
			break
		}
		log.Printf("⏳ Waiting for Neon DB to wake up (attempt %d/5): %v", i, err)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		log.Fatalf("❌ Database ping failed after retries: %v", err)
	}

	if err := db.RunMigrations(ctx, dbPool); err != nil {
		log.Fatalf("❌ Failed to apply database migrations: %v", err)
	}
	fmt.Println("🗄️ Database schema verified and up to date!")

	// initialize sqlc queries wrapper
	dbQueries := dbqueries.New(dbPool)
	_ = dbQueries

	maxHistorySlots := 20000
	cacheManager := cache.NewSessionCacheManager(maxHistorySlots)
	fmt.Printf("Pre-allocating dynamic multi-tenant session cache structures (max %d slots per session).\n", maxHistorySlots)

	engineConn, err := grpc.DialContext(
		context.Background(),
		getEnv("ENGINE_ADDR", "localhost:50052"),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatalf("failed to connect to engine control: %v", err)
	}
	defer engineConn.Close()

	sceneClient := pb.NewSimulationServiceClient(engineConn)
	controlClient := pb.NewControlServiceClient(engineConn)
	speedClient := pb.NewSpeedServiceClient(engineConn)

	wsHub := websocket.NewHub(sceneClient, controlClient)
	go wsHub.Run()

	fs := http.FileServer(http.Dir(getEnv("WEB_DIR", "../../../web")))
	http.Handle("/", fs)

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		websocket.ServeWs(wsHub, cacheManager, dbQueries, w, r)
	})

	authHandler := auth.NewAuthHandler(dbQueries)
	http.HandleFunc("/api/register", authHandler.HandleRegister)
	http.HandleFunc("/api/login", authHandler.HandleLogin)
	http.HandleFunc("/api/logout", authHandler.HandleLogout)

	http.HandleFunc("/api/scenes/shared/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		token := strings.TrimPrefix(r.URL.Path, "/api/scenes/shared/")
		if token == "" {
			http.Error(w, "Missing share token", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		scene, err := dbQueries.GetPublicSceneByToken(ctx, pgtype.Text{String: token, Valid: true})
		if err != nil {
			http.Error(w, "Shared scene not found", http.StatusNotFound)
			return
		}

		bodies, err := dbQueries.GetSceneBodiesBySceneId(ctx, scene.ID)
		if err != nil {
			http.Error(w, "Failed to load shared scene bodies", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":           scene.ID.String(),
			"name":         scene.Name,
			"descriptions": scene.Descriptions.String,
			"bodies":       bodies,
		})
	})

	webPort := getEnv("HTTP_PORT", ":8080")
	go func() {
		fmt.Printf("🌐 WebSocket Server listening for browser connections on port %s/ws...\n", webPort)
		if err := http.ListenAndServe(webPort, nil); err != nil {
			log.Fatalf("❌ Failed to activate HTTP WebSocket server: %v", err)
		}
	}()

	// Local port where C++ engine will connect
	grpcPort := getEnv("GRPC_PORT", ":50051")
	listener, err := net.Listen("tcp", grpcPort)
	if err != nil {
		log.Fatalf("❌ Failed to bind to network port %s: %v", grpcPort, err)
	}

	grpcServer := grpc.NewServer()

	simServer := &simulationServer{
		cacheManager: cacheManager, // connect cache to the network receiver
		wsHub:        wsHub,        // connect hub instance to gRPC receiver
	}

	pb.RegisterSimulationServiceServer(grpcServer, simServer)

	go func() {
		ticker := time.NewTicker(30 * time.Millisecond)
		defer ticker.Stop()

		for range ticker.C {
			updates := websocket.GlobalSpeedManager.PopAll()
			if len(updates) == 0 {
				continue
			}

			for sessionID, mult := range updates {
				log.Printf("🚀 [Go Hub] Forwarding latest speed for session %s -> %.3fx", sessionID, mult)

				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_, err := speedClient.UpdateSpeed(ctx, &pb.SpeedRequest{
					SessionId:  sessionID,
					Multiplier: mult,
				})
				cancel()

				if err != nil {
					log.Printf("❌ Forward speed failed for session %s: %v", sessionID, err)
				}
			}
		}
	}()

	fmt.Printf("gRPC Engine Hub listening on port %s...\n", grpcPort)

	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("❌ Failed to activate gRPC engine processing loop: %v", err)
	}
}
