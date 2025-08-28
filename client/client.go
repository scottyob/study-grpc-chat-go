package tui

// A simple program demonstrating the text area component from the Bubbles
// component library.

import (
	"context"
	"fmt"
	"gorpcchat/chat"
	pb "gorpcchat/chat"
	"log"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const gap = "\n\n"

// Run starts the TUI application
func Run() {
	// Create channels for interacting with the client
	setNickReq := make(chan string)
	sendMessageReq := make(chan string)

	p := tea.NewProgram(initialModel(setNickReq, sendMessageReq))
	conn, err := grpc.NewClient("localhost:9091", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}

	client := pb.NewChatClient((conn))
	sessionId := ""

	// Manage sending to the client, updating the TUI app on events
	go func() {
		for {
			select {
			case nick := <-setNickReq:
				resp, err := client.Join(context.Background(), &pb.JoinRequest{Nickname: nick})
				if err != nil {
					log.Fatalf("Error when sending join request: %v", err)
					continue
				}

				// Stream any messages from the server to the TUI app
				go func() {
					for {
						msg, err := resp.Recv()
						if err != nil {
							// Server disconnected??
							p.Printf("ERROR!! DANGER %v\n", err)
							return
						}
						if msg.SessionId != "" {
							sessionId = msg.SessionId
						}
						p.Send(msg)
						// p.Printf("Send message update: %v", msg)
					}
				}()

			case msg := <-sendMessageReq:
				client.Send(context.Background(), &pb.MessageRequest{Message: msg, SessionId: sessionId})
			}
		}
	}()

	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

type (
	errMsg error
)

// Messages to inject into the TUI app
type ServerMessageMsg string
type ClientStateMsg ClientState

// Enum for Client State
type ClientState int

const (
	Unregistered ClientState = iota
	Connected
)

type Model struct {
	viewport    viewport.Model
	messages    []string
	state       ClientState
	textarea    textarea.Model
	members     []string
	senderStyle lipgloss.Style
	systemStyle lipgloss.Style
	err         error
	setNickChan chan string
	sendMsgChan chan string
}

func initialModel(setNick chan string, sendMsg chan string) Model {
	ta := textarea.New()
	ta.Placeholder = "Choose a Nickname"
	ta.Focus()

	ta.Prompt = "┃ "
	ta.CharLimit = 280

	ta.SetWidth(30)
	ta.SetHeight(2)

	// Remove cursor line styling
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()

	ta.ShowLineNumbers = false

	vp := viewport.New(15, 5)

	ta.KeyMap.InsertNewline.SetEnabled(false)

	return Model{
		textarea:    ta,
		messages:    []string{},
		viewport:    vp,
		senderStyle: lipgloss.NewStyle().Foreground(lipgloss.Color("5")),
		systemStyle: lipgloss.NewStyle().Foreground(lipgloss.Color("1")),
		err:         nil,
		members:     []string{},
		state:       Unregistered,
		setNickChan: setNick,
		sendMsgChan: sendMsg,
	}
}

func (m Model) Init() tea.Cmd {
	return textarea.Blink
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var (
		tiCmd tea.Cmd
		vpCmd tea.Cmd
	)

	m.textarea, tiCmd = m.textarea.Update(msg)
	m.viewport, vpCmd = m.viewport.Update(msg)

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		membersWidth := 15 // Fixed width for simple members list
		m.viewport.Width = msg.Width - membersWidth
		m.textarea.SetWidth(msg.Width)
		m.viewport.Height = msg.Height - m.textarea.Height() - lipgloss.Height(gap)

		if len(m.messages) > 0 {
			// Wrap content before setting it.
			m.viewport.SetContent(lipgloss.NewStyle().Width(m.viewport.Width).Render(strings.Join(m.messages, "\n")))
		}
		m.viewport.GotoBottom()
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			fmt.Println(m.textarea.Value())
			return m, tea.Quit
		case tea.KeyEnter:
			switch m.state {
			case Unregistered:
				m.setNickChan <- m.textarea.Value()
			default:
				m.sendMsgChan <- m.textarea.Value()
			}
			// m.messages = append(m.messages, m.senderStyle.Render("You: ")+m.textarea.Value())
			// m.viewport.SetContent(lipgloss.NewStyle().Width(m.viewport.Width).Render(strings.Join(m.messages, "\n")))
			m.textarea.Reset()
			m.viewport.GotoBottom()
		}
	case *chat.ServerUpdate:
		if len(msg.Users) > 0 {
			// We need to update the connected users
			m.members = msg.GetUsers()
		}

		switch msg.Type {
		case chat.ServerMsgType_SERVERMSGTYPE_ACCEPTED:
			// Our nickname was accepted.  Change the state of the app
			m.state = Connected
			m.textarea.Placeholder = "Send a message"
			m.messages = append(m.messages, m.systemStyle.Render(msg.From)+": "+msg.Msg)
		case chat.ServerMsgType_SERVERMSGTYPE_USER_MESSAGE:
			m.messages = append(m.messages, m.senderStyle.Render(msg.From)+": "+msg.Msg)
		default:
			m.messages = append(m.messages, m.systemStyle.Render(msg.From)+": "+msg.Msg)
		}
		m.viewport.SetContent(lipgloss.NewStyle().Width(m.viewport.Width).Render(strings.Join(m.messages, "\n")))
		m.textarea.Reset()
		m.viewport.GotoBottom()

	// We handle errors just like any other message
	case errMsg:
		m.err = msg
		return m, nil
	}

	return m, tea.Batch(tiCmd, vpCmd)
}

func (m Model) View() string {
	// Create simple members list display
	membersDisplay := "Members:\n" + strings.Join(m.members, "\n")

	// Arrange viewport and members list side by side
	topSection := lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.viewport.View(),
		membersDisplay,
	)

	return fmt.Sprintf(
		"%s%s%s",
		topSection,
		gap,
		m.textarea.View(),
	)
}
