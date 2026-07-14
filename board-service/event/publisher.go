package event

import (
	"context"
	"log"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/user/trello-lite/board-service/model"
)

type EventPublisher interface {
	PublishDueDateEvent(ctx context.Context, card *model.Card, boardID, ownerID int64, eventType string)
	PublishCardAssignedEvent(ctx context.Context, card *model.Card, boardID, ownerID, assignedUserID int64, eventType string)
	PublishCommentAddedEvent(ctx context.Context, card *model.Card, boardID, ownerID, commenterID int64, commenterEmail, commentText string)
	PublishBoardUpdatedEvent(ctx context.Context, boardID int64)
}

type redisEventPublisher struct {
	rdb        *redis.Client
	streamName string
}

func NewRedisEventPublisher(redisAddr string, streamName string) EventPublisher {
	rdb := redis.NewClient(&redis.Options{
		Addr: redisAddr,
	})
	return &redisEventPublisher{
		rdb:        rdb,
		streamName: streamName,
	}
}

func (p *redisEventPublisher) PublishDueDateEvent(ctx context.Context, card *model.Card, boardID, ownerID int64, eventType string) {
	if card.DueDate == nil {
		return // only publish if a due date exists
	}

	values := map[string]interface{}{
		"card_id":          strconv.FormatInt(card.ID, 10),
		"title":            card.Title,
		"due_date":         card.DueDate.Format(time.RFC3339),
		"board_id":         strconv.FormatInt(boardID, 10),
		"owner_id":         strconv.FormatInt(ownerID, 10),
		"event_type":       eventType,
		"notification_type": "due_date",
		"timestamp":        time.Now().Format(time.RFC3339),
	}
	if card.AssignedUserID != nil {
		values["assigned_user_id"] = strconv.FormatInt(*card.AssignedUserID, 10)
	}

	log.Printf("Publishing due date event for card %d to stream '%s'", card.ID, p.streamName)
	
	err := p.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: p.streamName,
		Values: values,
	}).Err()

	if err != nil {
		log.Printf("Failed to publish due date event to Redis: %v", err)
	}
}

func (p *redisEventPublisher) PublishCardAssignedEvent(ctx context.Context, card *model.Card, boardID, ownerID, assignedUserID int64, eventType string) {
	values := map[string]interface{}{
		"card_id":          strconv.FormatInt(card.ID, 10),
		"title":            card.Title,
		"board_id":         strconv.FormatInt(boardID, 10),
		"owner_id":         strconv.FormatInt(ownerID, 10),
		"assigned_user_id": strconv.FormatInt(assignedUserID, 10),
		"event_type":       eventType,
		"notification_type": "card_assigned",
		"timestamp":        time.Now().Format(time.RFC3339),
	}

	log.Printf("Publishing assignment event for card %d to stream '%s'", card.ID, p.streamName)

	err := p.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: p.streamName,
		Values: values,
	}).Err()

	if err != nil {
		log.Printf("Failed to publish card assignment event to Redis: %v", err)
	}
}

func (p *redisEventPublisher) PublishCommentAddedEvent(ctx context.Context, card *model.Card, boardID, ownerID, commenterID int64, commenterEmail, commentText string) {
	values := map[string]interface{}{
		"card_id":          strconv.FormatInt(card.ID, 10),
		"title":            card.Title,
		"board_id":         strconv.FormatInt(boardID, 10),
		"owner_id":         strconv.FormatInt(ownerID, 10),
		"commenter_id":     strconv.FormatInt(commenterID, 10),
		"commenter_email":  commenterEmail,
		"comment_text":     commentText,
		"notification_type": "comment_added",
		"timestamp":        time.Now().Format(time.RFC3339),
	}
	if card.AssignedUserID != nil {
		values["assigned_user_id"] = strconv.FormatInt(*card.AssignedUserID, 10)
	}

	log.Printf("Publishing comment event for card %d to stream '%s'", card.ID, p.streamName)

	err := p.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: p.streamName,
		Values: values,
	}).Err()

	if err != nil {
		log.Printf("Failed to publish comment event to Redis: %v", err)
	}
}

func (p *redisEventPublisher) PublishBoardUpdatedEvent(ctx context.Context, boardID int64) {
	channel := "board_updates:" + strconv.FormatInt(boardID, 10)
	log.Printf("Publishing board update to Redis channel '%s'", channel)
	err := p.rdb.Publish(ctx, channel, "updated").Err()
	if err != nil {
		log.Printf("Failed to publish board update event to Redis: %v", err)
	}
}
