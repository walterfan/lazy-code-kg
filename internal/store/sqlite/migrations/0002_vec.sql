-- 0002_vec.sql adds the join table that maps sqlite-vec virtual table
-- rowids back to chunk IDs. The per-(provider, model, dimension) virtual
-- tables themselves are created on demand by the vec store at embed time
-- because their column type encodes the dimension and we don't know it
-- until the first response from a configured provider arrives.
--
-- The tier-1 `embeddings` metadata table is unchanged; tier-2 just starts
-- writing to it.

CREATE TABLE vec_chunks_index (
    vec_table TEXT NOT NULL,
    rowid INTEGER NOT NULL,
    chunk_id TEXT NOT NULL,
    PRIMARY KEY (vec_table, rowid)
);

CREATE INDEX idx_vec_chunks_chunk ON vec_chunks_index(chunk_id);
CREATE INDEX idx_vec_chunks_table ON vec_chunks_index(vec_table);
