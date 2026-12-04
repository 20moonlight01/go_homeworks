package trip

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

func (r *Repository) InsertProcessedCommand(ctx context.Context, commandID, tripID uuid.UUID) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	sqlText, args, err := psqlBuilder.
		Insert("processed_commands").
		Columns("command_id", "trip_id").
		Values(commandID, tripID).
		Suffix("ON CONFLICT (command_id) DO NOTHING").
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build insert processed command query: %w", err)
	}

	result, err := r.exec(ctx).Exec(ctx, sqlText, args...)
	if err != nil {
		return false, fmt.Errorf("insert processed command: %w", err)
	}
	return result.RowsAffected() == 1, nil
}
