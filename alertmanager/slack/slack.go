package slack

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/abahmed/kwatch/config"
	"github.com/abahmed/kwatch/constant"
	"github.com/abahmed/kwatch/event"

	"github.com/sirupsen/logrus"
	slackClient "github.com/slack-go/slack"
)

const (
	chunkSize = 2000
)

type Slack struct {
	webhook string
	token   string
	title   string
	text    string

	// channel is used by legacy webhook to send messages to specific channel,
	// instead of default one. Required when using token-based authentication.
	channel string

	// reference for general app configuration
	appCfg *config.App

	// send is used for webhook-based messaging
	send func(url string, msg *slackClient.WebhookMessage) error

	// client is used for token-based messaging
	client *slackClient.Client

	// postMessage posts to a channel using the token-based client
	postMessage func(
		channelID string,
		options ...slackClient.MsgOption) (string, string, error)

	// routes send events to additional channels based on their labels.
	// Only supported with token-based authentication.
	routes []route
}

// NewSlack returns new Slack instance
func NewSlack(config map[string]interface{}, appCfg *config.App) *Slack {
	token, _ := config["token"].(string)
	webhook, _ := config["webhook"].(string)
	channel, _ := config["channel"].(string)
	title, _ := config["title"].(string)
	text, _ := config["text"].(string)

	// Fall back to environment variables if config values are not set
	if len(token) == 0 {
		token = os.Getenv("SLACK_TOKEN")
	}
	if len(channel) == 0 {
		channel = os.Getenv("SLACK_CHANNEL")
	}
	if len(webhook) == 0 {
		webhook = os.Getenv("SLACK_WEBHOOK")
	}

	// Token takes precedence over webhook
	if len(token) > 0 {
		if len(channel) == 0 {
			logrus.Warnf("initializing slack with token requires channel")
			return nil
		}

		routes, err := parseRoutes(config["routes"])
		if err != nil {
			logrus.Errorf("initializing slack failed: %s", err)
			return nil
		}

		logrus.Infof("initializing slack with token for channel: %s", channel)
		client := slackClient.New(token)
		return &Slack{
			token:       token,
			channel:     channel,
			title:       title,
			text:        text,
			client:      client,
			postMessage: client.PostMessage,
			routes:      routes,
			appCfg:      appCfg,
		}
	}

	// Fall back to webhook mode
	if len(webhook) == 0 {
		logrus.Warnf("initializing slack with empty webhook url")
		return nil
	}

	if config["routes"] != nil {
		logrus.Warnf("slack routes require token mode; ignoring routes")
	}

	logrus.Infof("initializing slack with webhook url: %s", webhook)

	return &Slack{
		webhook: webhook,
		channel: channel,
		title:   title,
		text:    text,
		send:    slackClient.PostWebhook,
		appCfg:  appCfg,
	}
}

// Name returns name of the provider
func (s *Slack) Name() string {
	return "Slack"
}

// SendEvent sends event to the provider
func (s *Slack) SendEvent(ev *event.Event) error {
	logrus.Infof("sending to slack event: %v", ev)

	// use custom title if it's provided, otherwise use default
	title := s.title
	if len(title) == 0 {
		title = constant.DefaultTitle
	}

	// use custom text if it's provided, otherwise use default
	text := s.text
	if len(text) == 0 {
		text = constant.DefaultText
	}

	fields := []*slackClient.TextBlockObject{
		markdownF("*Cluster*\n%s", s.appCfg.ClusterName),
		markdownF("*Name*\n%s", ev.PodName),
		markdownF("*Container*\n%s", ev.ContainerName),
		markdownF("*Namespace*\n%s", ev.Namespace),
		markdownF("*Reason*\n%s", ev.Reason),
	}

	// link to the Argo CD application if one manages the workload
	if len(ev.ArgoCDURL) > 0 {
		fields = append(fields, markdownF("*Argo CD*\n<%s|%s>",
			linkEscaper.Replace(ev.ArgoCDURL),
			linkEscaper.Replace(ev.ArgoCDApp)))
	}

	blocks := []slackClient.Block{
		markdownSection(title),
		plainSection(text),
		slackClient.SectionBlock{
			Type:   "section",
			Fields: fields,
		},
	}

	// add events part if it exists
	events := strings.TrimSpace(ev.Events)
	if len(events) > 0 {
		blocks = append(blocks,
			markdownSection(":mag: *Events*"))

		for _, chunk := range chunks(events, chunkSize) {
			blocks = append(blocks,
				markdownSectionF("```%s```", chunk))
		}
	}

	// add logs part if it exists
	logs := strings.TrimSpace(ev.Logs)
	if len(logs) > 0 {
		blocks = append(blocks,
			markdownSection(":memo: *Logs*"))

		for _, chunk := range chunks(logs, chunkSize) {
			blocks = append(blocks,
				markdownSectionF("```%s```", chunk))
		}
	}

	// send message
	return s.sendAPI(&slackClient.WebhookMessage{
		Blocks: &slackClient.Blocks{
			BlockSet: append(blocks, markdownSection(constant.Footer)),
		},
	}, s.channelsForEvent(ev))
}

// SendMessage sends text message to the provider
func (s *Slack) SendMessage(msg string) error {
	return s.sendAPI(&slackClient.WebhookMessage{
		Text: msg,
	}, s.channelsForEvent(&event.Event{}))
}

// channelsForEvent returns channels of all routes matching event labels,
// deduplicated in first-seen order, or the default channel if none match
func (s *Slack) channelsForEvent(ev *event.Event) []string {
	var channels []string
	seen := map[string]struct{}{}
	add := func(ch string) {
		if _, ok := seen[ch]; !ok {
			seen[ch] = struct{}{}
			channels = append(channels, ch)
		}
	}
	for _, r := range s.routes {
		if !r.matches(ev.Labels) {
			continue
		}
		for _, ch := range r.channels {
			add(ch)
		}
		if r.includeDefault {
			add(s.channel)
		}
	}
	if len(channels) == 0 {
		return []string{s.channel}
	}
	return channels
}

func (s *Slack) sendAPI(
	msg *slackClient.WebhookMessage, channels []string) error {
	// Use token-based API if client is configured
	if s.client != nil {
		options := []slackClient.MsgOption{}
		if msg.Blocks != nil && len(msg.Blocks.BlockSet) > 0 {
			options = append(options, slackClient.MsgOptionBlocks(msg.Blocks.BlockSet...))
		}
		if len(msg.Text) > 0 {
			options = append(options, slackClient.MsgOptionText(msg.Text, false))
		}

		if len(channels) == 0 {
			channels = []string{s.channel}
		}
		var errs []error
		for _, ch := range channels {
			if _, _, err := s.postMessage(ch, options...); err != nil {
				errs = append(errs, fmt.Errorf("slack channel %q: %w", ch, err))
			}
		}
		return errors.Join(errs...)
	}

	// Fall back to webhook
	if len(s.channel) > 0 {
		msg.Channel = s.channel
	}
	return s.send(s.webhook, msg)
}

// linkEscaper escapes the characters Slack reads as control characters in
// mrkdwn text, so they cannot end a <url|text> link early
var linkEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func chunks(s string, chunkSize int) []string {
	if chunkSize >= len(s) {
		return []string{s}
	}
	var chunks []string = make([]string, 0, (len(s)-1)/chunkSize+1)
	currentLen := 0
	currentStart := 0
	for i := range s {
		if currentLen == chunkSize {
			chunks = append(chunks, s[currentStart:i])
			currentLen = 0
			currentStart = i
		}
		currentLen++
	}
	chunks = append(chunks, s[currentStart:])
	return chunks
}

func plainSection(txt string) slackClient.SectionBlock {
	return slackClient.SectionBlock{
		Type: "section",
		Text: slackClient.NewTextBlockObject(
			slackClient.PlainTextType,
			txt,
			true,
			false),
	}
}

func markdownSection(txt string) slackClient.SectionBlock {
	return slackClient.SectionBlock{
		Type: "section",
		Text: slackClient.NewTextBlockObject(
			slackClient.MarkdownType,
			txt,
			false,
			true),
	}
}

func markdownF(format string, a ...interface{}) *slackClient.TextBlockObject {
	return slackClient.NewTextBlockObject(
		slackClient.MarkdownType,
		fmt.Sprintf(format, a...),
		false,
		true)
}

func markdownSectionF(
	format string, a ...interface{}) slackClient.SectionBlock {
	return slackClient.SectionBlock{
		Type: "section",
		Text: markdownF(format, a...),
	}
}
