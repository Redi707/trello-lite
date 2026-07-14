package service

import (
	"context"
	"errors"
	"time"

	"github.com/user/trello-lite/board-service/event"
	"github.com/user/trello-lite/board-service/model"
	"github.com/user/trello-lite/board-service/repository"
)

var (
	ErrUnauthorized = errors.New("unauthorized to access this resource")
)

type BoardService interface {
	CreateBoard(ctx context.Context, ownerID int64, title string) (*model.Board, error)
	GetBoards(ctx context.Context, ownerID int64) ([]model.Board, error)
	GetBoardDetail(ctx context.Context, ownerID int64, boardID int64) (*model.Board, error)
	ArchiveBoard(ctx context.Context, ownerID int64, boardID int64) error
	RestoreBoard(ctx context.Context, ownerID int64, boardID int64) error
	GetArchivedBoards(ctx context.Context, ownerID int64) ([]model.Board, error)
	
	CreateList(ctx context.Context, ownerID int64, boardID int64, title string, position int) (*model.List, error)
	GetLists(ctx context.Context, ownerID int64, boardID int64) ([]model.List, error)
	
	CreateCard(ctx context.Context, ownerID int64, boardID int64, listID int64, title, description string, position int, dueDate *time.Time, assignedUserID *int64, priority string) (*model.Card, error)
	UpdateCard(ctx context.Context, ownerID int64, boardID int64, cardID int64, listID int64, title, description string, position int, dueDate *time.Time, assignedUserID *int64, priority string) (*model.Card, error)
	GetCardByID(ctx context.Context, ownerID int64, boardID int64, cardID int64) (*model.Card, error)
	DeleteCard(ctx context.Context, ownerID int64, boardID int64, cardID int64) error
	ReorderCards(ctx context.Context, ownerID int64, boardID int64, listID int64, cardIDs []int64) error
	ArchiveCard(ctx context.Context, ownerID int64, boardID int64, cardID int64) error
	RestoreCard(ctx context.Context, ownerID int64, boardID int64, cardID int64) error
	GetArchivedCards(ctx context.Context, ownerID int64, boardID int64) ([]model.Card, error)
	GetAssignedCards(ctx context.Context, userID int64) ([]model.Card, error)
	
	CreateComment(ctx context.Context, ownerID int64, boardID int64, cardID int64, commenterID int64, commenterEmail string, text string) (*model.Comment, error)
	GetCommentsByCard(ctx context.Context, ownerID int64, boardID int64, cardID int64) ([]model.Comment, error)

	// Labels
	CreateLabel(ctx context.Context, ownerID int64, boardID int64, name, color string) (*model.Label, error)
	GetLabels(ctx context.Context, ownerID int64, boardID int64) ([]model.Label, error)
	DeleteLabel(ctx context.Context, ownerID int64, boardID int64, labelID int64) error
	AddLabelToCard(ctx context.Context, ownerID int64, boardID int64, cardID, labelID int64) error
	RemoveLabelFromCard(ctx context.Context, ownerID int64, boardID int64, cardID, labelID int64) error

	// Board Members & Roles
	AddBoardMember(ctx context.Context, ownerID int64, boardID int64, targetUserID int64, role string) error
	RemoveBoardMember(ctx context.Context, ownerID int64, boardID int64, targetUserID int64) error
	GetBoardMembers(ctx context.Context, ownerID int64, boardID int64) ([]model.BoardMember, error)
	GetBoardMemberRole(ctx context.Context, boardID, userID int64) (string, error)

	// Search
	Search(ctx context.Context, userID int64, query string) ([]model.Board, []model.Card, []model.Comment, error)

	// Analytics / History
	GetCardHistory(ctx context.Context, ownerID int64, boardID int64) ([]model.CardHistory, error)
}

type boardService struct {
	repo      repository.BoardRepository
	publisher event.EventPublisher
}

func NewBoardService(repo repository.BoardRepository, publisher event.EventPublisher) BoardService {
	return &boardService{
		repo:      repo,
		publisher: publisher,
	}
}

func (s *boardService) CreateBoard(ctx context.Context, ownerID int64, title string) (*model.Board, error) {
	board, err := s.repo.CreateBoard(ownerID, title)
	if err != nil {
		return nil, err
	}

	defaultLists := []string{"To Do", "In Progress", "Ready To Test", "Completed"}
	for idx, listTitle := range defaultLists {
		_, err := s.repo.CreateList(board.ID, listTitle, idx+1)
		if err != nil {
			return nil, err
		}
	}

	return board, nil
}

func (s *boardService) GetBoards(ctx context.Context, ownerID int64) ([]model.Board, error) {
	return s.repo.GetBoards(ownerID)
}

func (s *boardService) GetBoardDetail(ctx context.Context, ownerID int64, boardID int64) (*model.Board, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}

	board, err := s.repo.GetBoardByID(ownerID, boardID)
	if err != nil {
		return nil, err
	}

	lists, err := s.repo.GetLists(boardID)
	if err != nil {
		return nil, err
	}

	if len(lists) == 0 {
		defaultLists := []string{"To Do", "In Progress", "Ready To Test", "Completed"}
		for idx, listTitle := range defaultLists {
			_, err := s.repo.CreateList(boardID, listTitle, idx+1)
			if err != nil {
				return nil, err
			}
		}
		// Refetch lists
		lists, err = s.repo.GetLists(boardID)
		if err != nil {
			return nil, err
		}
	}

	for i := range lists {
		cards, err := s.repo.GetCardsByList(lists[i].ID)
		if err != nil {
			return nil, err
		}
		lists[i].Cards = cards
	}
	
	board.Lists = lists
	return board, nil
}

func (s *boardService) CreateList(ctx context.Context, ownerID int64, boardID int64, title string, position int) (*model.List, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}

	list, err := s.repo.CreateList(boardID, title, position)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return list, err
}

func (s *boardService) GetLists(ctx context.Context, ownerID int64, boardID int64) ([]model.List, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}

	return s.repo.GetLists(boardID)
}

func (s *boardService) CreateCard(ctx context.Context, ownerID int64, boardID int64, listID int64, title, description string, position int, dueDate *time.Time, assignedUserID *int64, priority string) (*model.Card, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}

	card, err := s.repo.CreateCard(listID, title, description, position, dueDate, assignedUserID, priority)
	if err != nil {
		return nil, err
	}

	if dueDate != nil {
		s.publisher.PublishDueDateEvent(ctx, card, boardID, ownerID, "created")
	}
	if assignedUserID != nil {
		s.publisher.PublishCardAssignedEvent(ctx, card, boardID, ownerID, *assignedUserID, "created")
	}

	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}

	return card, nil
}

func (s *boardService) UpdateCard(ctx context.Context, ownerID int64, boardID int64, cardID int64, listID int64, title, description string, position int, dueDate *time.Time, assignedUserID *int64, priority string) (*model.Card, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}

	origCard, _ := s.repo.GetCardByID(cardID)

	card, err := s.repo.UpdateCard(cardID, listID, title, description, position, dueDate, assignedUserID, priority)
	if err != nil {
		return nil, err
	}

	if dueDate != nil {
		s.publisher.PublishDueDateEvent(ctx, card, boardID, ownerID, "updated")
	}
	if assignedUserID != nil && (origCard == nil || origCard.AssignedUserID == nil || *origCard.AssignedUserID != *assignedUserID) {
		s.publisher.PublishCardAssignedEvent(ctx, card, boardID, ownerID, *assignedUserID, "updated")
	}

	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}

	return card, nil
}

func (s *boardService) CreateComment(ctx context.Context, ownerID int64, boardID int64, cardID int64, commenterID int64, commenterEmail string, text string) (*model.Comment, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}

	comment, err := s.repo.CreateComment(cardID, commenterID, commenterEmail, text)
	if err != nil {
		return nil, err
	}

	card, err := s.repo.GetCardByID(cardID)
	if err == nil {
		s.publisher.PublishCommentAddedEvent(ctx, card, boardID, ownerID, commenterID, commenterEmail, text)
	}

	return comment, nil
}

func (s *boardService) GetCommentsByCard(ctx context.Context, ownerID int64, boardID int64, cardID int64) ([]model.Comment, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}

	return s.repo.GetCommentsByCard(cardID)
}

func (s *boardService) GetCardByID(ctx context.Context, ownerID int64, boardID int64, cardID int64) (*model.Card, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}

	return s.repo.GetCardByID(cardID)
}

func (s *boardService) DeleteCard(ctx context.Context, ownerID int64, boardID int64, cardID int64) error {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}

	err = s.repo.DeleteCard(cardID)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) ReorderCards(ctx context.Context, ownerID int64, boardID int64, listID int64, cardIDs []int64) error {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}

	err = s.repo.ReorderCards(listID, cardIDs)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) ArchiveBoard(ctx context.Context, ownerID int64, boardID int64) error {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}
	err = s.repo.ArchiveBoard(boardID)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) RestoreBoard(ctx context.Context, ownerID int64, boardID int64) error {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}
	err = s.repo.RestoreBoard(boardID)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) GetArchivedBoards(ctx context.Context, ownerID int64) ([]model.Board, error) {
	return s.repo.GetArchivedBoards(ownerID)
}

func (s *boardService) ArchiveCard(ctx context.Context, ownerID int64, boardID int64, cardID int64) error {
	if boardID == 0 {
		var err error
		boardID, err = s.repo.GetBoardIDByCardID(cardID)
		if err != nil {
			return err
		}
	}
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}
	err = s.repo.ArchiveCard(cardID)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) RestoreCard(ctx context.Context, ownerID int64, boardID int64, cardID int64) error {
	if boardID == 0 {
		var err error
		boardID, err = s.repo.GetBoardIDByCardID(cardID)
		if err != nil {
			return err
		}
	}
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}
	err = s.repo.RestoreCard(cardID)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) GetArchivedCards(ctx context.Context, ownerID int64, boardID int64) ([]model.Card, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}
	return s.repo.GetArchivedCards(boardID)
}

func (s *boardService) GetAssignedCards(ctx context.Context, userID int64) ([]model.Card, error) {
	return s.repo.GetAssignedCards(userID)
}

func (s *boardService) CreateLabel(ctx context.Context, ownerID int64, boardID int64, name, color string) (*model.Label, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}
	label, err := s.repo.CreateLabel(boardID, name, color)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return label, err
}

func (s *boardService) GetLabels(ctx context.Context, ownerID int64, boardID int64) ([]model.Label, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}
	return s.repo.GetLabels(boardID)
}

func (s *boardService) DeleteLabel(ctx context.Context, ownerID int64, boardID int64, labelID int64) error {
	if boardID == 0 {
		var err error
		boardID, err = s.repo.GetBoardIDByLabelID(labelID)
		if err != nil {
			return err
		}
	}
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}
	err = s.repo.DeleteLabel(labelID)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) AddLabelToCard(ctx context.Context, ownerID int64, boardID int64, cardID, labelID int64) error {
	if boardID == 0 {
		var err error
		boardID, err = s.repo.GetBoardIDByCardID(cardID)
		if err != nil {
			return err
		}
	}
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}
	err = s.repo.AddLabelToCard(cardID, labelID)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) RemoveLabelFromCard(ctx context.Context, ownerID int64, boardID int64, cardID, labelID int64) error {
	if boardID == 0 {
		var err error
		boardID, err = s.repo.GetBoardIDByCardID(cardID)
		if err != nil {
			return err
		}
	}
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}
	err = s.repo.RemoveLabelFromCard(cardID, labelID)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) AddBoardMember(ctx context.Context, ownerID int64, boardID int64, targetUserID int64, role string) error {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}
	board, err := s.repo.GetBoardByID(ownerID, boardID)
	if err != nil {
		return err
	}
	if board.OwnerID != ownerID {
		return ErrUnauthorized
	}
	err = s.repo.AddBoardMember(boardID, targetUserID, role)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) RemoveBoardMember(ctx context.Context, ownerID int64, boardID int64, targetUserID int64) error {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrUnauthorized
	}
	board, err := s.repo.GetBoardByID(ownerID, boardID)
	if err != nil {
		return err
	}
	if board.OwnerID != ownerID {
		return ErrUnauthorized
	}
	err = s.repo.RemoveBoardMember(boardID, targetUserID)
	if err == nil {
		s.publisher.PublishBoardUpdatedEvent(ctx, boardID)
	}
	return err
}

func (s *boardService) GetBoardMembers(ctx context.Context, ownerID int64, boardID int64) ([]model.BoardMember, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}
	return s.repo.GetBoardMembers(boardID)
}

func (s *boardService) GetBoardMemberRole(ctx context.Context, boardID, userID int64) (string, error) {
	return s.repo.GetBoardMemberRole(boardID, userID)
}

func (s *boardService) Search(ctx context.Context, userID int64, query string) ([]model.Board, []model.Card, []model.Comment, error) {
	return s.repo.Search(userID, query)
}

func (s *boardService) GetCardHistory(ctx context.Context, ownerID int64, boardID int64) ([]model.CardHistory, error) {
	owned, err := s.repo.VerifyBoardOwner(ownerID, boardID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrUnauthorized
	}
	return s.repo.GetCardHistory(boardID)
}
