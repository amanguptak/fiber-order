package grpc

import (
	"context"

	pb "github.com/amanguptak/internal/pb/themes/v1"
	"github.com/amanguptak/services/product/models"
	"github.com/amanguptak/services/product/repositories"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type ThemeServiceServer struct {
	pb.UnimplementedThemeServiceServer
	repo repositories.ThemeRepo
}

func NewThemeServiceServer(repo repositories.ThemeRepo) *ThemeServiceServer {
	return &ThemeServiceServer{repo: repo}
}

func (s *ThemeServiceServer) CreateTheme(ctx context.Context, req *pb.CreateThemeRequest) (*pb.ThemeResponse, error) {
	theme := &models.Theme{
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		Currency:    req.Category,
		IsPremium:   req.IsPremium,
		PreviewURL:  req.PreviewUrl,
		Category:    req.Category,
	}

	if err := s.repo.Create(ctx, theme); err != nil {
		return nil, status.Error(codes.Internal, "failed to create theme")
	}

	return &pb.ThemeResponse{
		Theme: &pb.Theme{
			Id:          theme.ID.String(),
			Name:        theme.Name,
			Description: theme.Description,
			Price:       theme.Price,
			Currency:    theme.Currency,
			IsPremium:   theme.IsPremium,
			PreviewUrl:  theme.PreviewURL,
			CreatedAt:   timestamppb.New(theme.CreatedAt),
		},
	}, nil
}

func (s *ThemeServiceServer) UpdateTheme(ctx context.Context, req *pb.UpdateThemeRequest) (*pb.ThemeResponse, error) {
	themeID, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid theme ID")
	}
	theme, err := s.repo.GetByID(ctx, themeID)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to fetch theme")
	}
	if theme == nil {
		return nil, status.Error(codes.NotFound, "theme not found")
	}
	// Update fields
	theme.Name = req.Name
	theme.Description = req.Description
	theme.Price = req.Price
	theme.Currency = req.Currency
	theme.IsPremium = req.IsPremium
	theme.PreviewURL = req.PreviewUrl
	theme.Category = req.Category

	if err := s.repo.Update(ctx, theme); err != nil {
		return nil, status.Error(codes.Internal, "failed to update theme")
	}

	return &pb.ThemeResponse{
		Theme: &pb.Theme{
			Id:          theme.ID.String(),
			Name:        theme.Name,
			Description: theme.Description,
			Price:       theme.Price,
			Currency:    theme.Currency,
			IsPremium:   theme.IsPremium,
			PreviewUrl:  theme.PreviewURL,
			CreatedAt:   timestamppb.New(theme.CreatedAt),
		},
	}, nil
}

func (s *ThemeServiceServer) DeleteTheme(ctx context.Context, req *pb.DeleteThemeRequest) (*pb.DeleteThemeResponse, error) {
	// Parse UUID
	themeID, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid theme ID")
	}
	// Delete from DB
	if err := s.repo.Delete(ctx, themeID); err != nil {
		return &pb.DeleteThemeResponse{
			Success: false,
			Message: "failed to delete theme",
		}, nil
	}
	return &pb.DeleteThemeResponse{
		Success: true,
		Message: "theme deleted successfully",
	}, nil
}

func (s *ThemeServiceServer) GetThemeById(ctx context.Context, req *pb.GetThemeRequest) (*pb.ThemeResponse, error) {

	themeID, err := uuid.Parse(req.ThemeId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid theme ID format")
	}
	theme, err := s.repo.GetByID(ctx, themeID)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to retrive theme")
	}

	if theme == nil {
		return nil, status.Error(codes.NotFound, "theme not found")
	}
	return &pb.ThemeResponse{
		Theme: &pb.Theme{
			Id:          theme.ID.String(),
			Name:        theme.Name,
			Description: theme.Description,
			Price:       theme.Price,
			Currency:    theme.Currency,
			IsPremium:   theme.IsPremium,
			PreviewUrl:  theme.PreviewURL,
			CreatedAt:   timestamppb.New(theme.CreatedAt),
		},
	}, nil
}

func (s *ThemeServiceServer) ListThemes(ctx context.Context, req *pb.ListThemesRequest) (*pb.ListThemesResponse, error) {
	limit := int(req.Limit)
	offset := int(req.Offset)

	if limit == 0 {
		limit = 10
	}

	themes, totalCount, err := s.repo.List(ctx, req.Category, nil, limit, offset)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list themes")
	}

	protoThemes := make([]*pb.Theme, len(themes))
	// i is used here to get index its go for loop feature
	for i, t := range themes {
		protoThemes[i] = &pb.Theme{
			Id:          t.ID.String(),
			Name:        t.Name,
			Description: t.Description,
			Price:       t.Price,
			Currency:    t.Currency,
			IsPremium:   t.IsPremium,
			PreviewUrl:  t.PreviewURL,
			CreatedAt:   timestamppb.New(t.CreatedAt),
		}
	}

	return &pb.ListThemesResponse{
		Themes:     protoThemes,
		TotalCount: int32(totalCount),
	}, nil
}

func (s *ThemeServiceServer) VerifyOwnership(ctx context.Context, req *pb.VerifyOwnershipRequest) (*pb.VerifyOwnershipResponse, error) {
	// This RPC should be handled by the Auth Service (User Inventory).
	// Product Service doesn't track who owns what.
	return nil, status.Error(codes.Unimplemented, "VerifyOwnership should be called on Auth Service")
}
