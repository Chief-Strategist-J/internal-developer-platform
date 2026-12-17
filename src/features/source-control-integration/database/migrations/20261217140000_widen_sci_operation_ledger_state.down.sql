UPDATE source_control_integration.operation_ledger SET state = 'failed' WHERE char_length(state) > 16;
ALTER TABLE source_control_integration.operation_ledger ALTER COLUMN state TYPE varchar(16);
