-- name: ChangeChirpyRedStatus :exec
UPDATE users
SET is_chirpy_red=$2, updated_at = NOW()
WHERE id=$1;