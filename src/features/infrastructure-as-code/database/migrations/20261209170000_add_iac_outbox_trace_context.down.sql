-- migration:      20261209170000
-- description:    forward-only additive column is kept (data-preserving); nothing to revert

SET lock_timeout = '3s';
SET statement_timeout = '5min';
