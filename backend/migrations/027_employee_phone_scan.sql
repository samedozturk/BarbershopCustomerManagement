ALTER TABLE business_memberships
    ADD COLUMN employee_face_revision bigint NOT NULL DEFAULT 0,
    ADD COLUMN employee_face_model text;

UPDATE business_memberships m
SET employee_face_model = 'sface-2021dec-yunet-2023mar-v1'
WHERE m.removed_at IS NULL
  AND (SELECT COUNT(*) FROM employee_face_embeddings e WHERE e.business_id=m.business_id AND e.membership_id=m.id) BETWEEN 3 AND 5
  AND NOT EXISTS (
      SELECT 1 FROM employee_face_embeddings a
      LEFT JOIN employee_face_embeddings b
        ON b.business_id=a.business_id AND b.membership_id=a.membership_id AND b.id>a.id
      WHERE a.business_id=m.business_id AND a.membership_id=m.id
        AND (a.model_version <> 'sface-2021dec-yunet-2023mar-v1'
          OR abs(vector_norm(a.embedding)-1)>0.01 OR (a.embedding <=> b.embedding)>0.55)
  );

DELETE FROM face_enrollment_jobs WHERE customer_id IS NULL;
