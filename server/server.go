package server

import (
	"context"
	"fmt"
	pb "gorpcchat/chat"
	"log"
	"net"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type client struct {
	nickname  string
	sessionID string
	stream    grpc.ServerStreamingServer[pb.ServerUpdate]
}

type chatServer struct {
	pb.UnimplementedChatServer
	clients map[string]*client // sessionID -> client
	mu      sync.RWMutex
	i       int
}

func newServer() *chatServer {
	s := &chatServer{
		clients: make(map[string]*client),
	}
	return s
}

// Join implements the Join RPC method
func (s *chatServer) Join(req *pb.JoinRequest, stream grpc.ServerStreamingServer[pb.ServerUpdate]) error {
	log.Println("Got a join request")
	// Check if nickname is already in use
	s.mu.RLock()
	for _, client := range s.clients {
		if client.nickname == req.Nickname {
			s.mu.RUnlock()
			// Send nickname in use message
			return stream.Send(&pb.ServerUpdate{
				Type: pb.ServerMsgType_SERVERMSGTYPE_NICK_IN_USE,
				Msg:  "Nickname is already in use",
			})
		}
	}
	s.mu.RUnlock()

	// Generate a unique session ID
	sessionID := fmt.Sprintf("session_%d", time.Now().UnixNano())

	// Create new client
	newClient := &client{
		nickname:  req.Nickname,
		sessionID: sessionID,
		stream:    stream,
	}

	// Add client to the server
	s.mu.Lock()
	s.clients[sessionID] = newClient
	s.mu.Unlock()

	// Send acceptance message
	err := stream.Send(&pb.ServerUpdate{
		Type:      pb.ServerMsgType_SERVERMSGTYPE_ACCEPTED,
		Msg:       fmt.Sprintf("Welcome to the chat! %d", s.i),
		SessionId: sessionID,
	})
	s.i++
	if err != nil {
		s.removeClient(sessionID)
		return err
	}
	log.Println("Sent accepted message")

	// Build a list of users
	users := make([]string, 0, len(s.clients))
	s.mu.RLock()
	for _, client := range s.clients {
		users = append(users, client.nickname)
	}
	s.mu.RUnlock()

	// Broadcast that user joined
	s.broadcast(&pb.ServerUpdate{
		Type:  pb.ServerMsgType_SERVERMSGTYPE_SYSTEM_MESSAGE,
		Msg:   fmt.Sprintf("%s joined the chat", req.Nickname),
		From:  "#System",
		Users: users,
	})

	// Keep the connection alive and handle disconnection
	<-stream.Context().Done()

	// Remove client when disconnected
	s.removeClient(sessionID)

	users = make([]string, 0, len(s.clients))
	s.mu.RLock()
	for _, client := range s.clients {
		users = append(users, client.nickname)
	}
	s.mu.RUnlock()

	// Broadcast that user left
	s.broadcast(&pb.ServerUpdate{
		Type:  pb.ServerMsgType_SERVERMSGTYPE_SYSTEM_MESSAGE,
		Msg:   fmt.Sprintf("%s left the chat", req.Nickname),
		From:  "#System",
		Users: users,
	})

	return nil
}

// removeClient removes a client from the server
func (s *chatServer) removeClient(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, sessionID)
}

// broadcast sends a message to all connected clients except the sender
func (s *chatServer) broadcast(update *pb.ServerUpdate) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, clientConn := range s.clients {
		// Send in a goroutine to avoid blocking
		go func(c *client) {
			if err := c.stream.Send(update); err != nil {
				log.Printf("Failed to send message to client %s: %v", c.nickname, err)
			}
		}(clientConn)
	}
}

// Send implements the Send RPC method
func (s *chatServer) Send(ctx context.Context, req *pb.MessageRequest) (*pb.SendResponse, error) {
	// Find the client by session ID
	s.mu.RLock()
	client, exists := s.clients[req.SessionId]
	s.mu.RUnlock()

	if !exists {
		return nil, status.Errorf(codes.NotFound, "Session not found")
	}

	// Broadcast the message to all other clients
	s.broadcast(&pb.ServerUpdate{
		Type: pb.ServerMsgType_SERVERMSGTYPE_USER_MESSAGE,
		From: client.nickname,
		Msg:  req.Message,
	})

	return &pb.SendResponse{}, nil
}

func Run() {
	// Create a TCP server
	s, err := net.Listen("tcp", ":9091")
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	// Hook it up to the gRPC server
	grpcServer := grpc.NewServer()
	pb.RegisterChatServer(grpcServer, newServer())
	grpcServer.Serve((s))
}
