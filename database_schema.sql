-- Background Job Service Database Schema
-- PostgreSQL initialization script

-- Create user first
DO
$do$
BEGIN
   IF NOT EXISTS (
      SELECT FROM pg_catalog.pg_roles
      WHERE  rolname = 'background_job_user') THEN
      CREATE ROLE background_job_user LOGIN PASSWORD 'nghia123' SUPERUSER;
   END IF;
END
$do$;

GRANT ALL PRIVILEGES ON DATABASE background_job_service TO background_job_user;

-- Create database (if running locally)
-- CREATE DATABASE background_job_service;
-- \c background_job_service;

-- Enable UUID extension
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- Grant schema privileges
GRANT ALL ON SCHEMA public TO background_job_user;
GRANT CREATE ON SCHEMA public TO background_job_user;
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO background_job_user;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO background_job_user;

-- Drop tables if they exist (for clean setup)
DROP TABLE IF EXISTS audit_logs CASCADE;
DROP TABLE IF EXISTS job_logs CASCADE;
DROP TABLE IF EXISTS job_executions CASCADE;
DROP TABLE IF EXISTS background_jobs CASCADE;
DROP TABLE IF EXISTS role_permissions CASCADE;
DROP TABLE IF EXISTS users CASCADE;
DROP TABLE IF EXISTS permissions CASCADE;
DROP TABLE IF EXISTS roles CASCADE;

-- Create roles table
CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(50) UNIQUE NOT NULL,
    description TEXT,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create permissions table
CREATE TABLE permissions (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(100) UNIQUE NOT NULL,
    resource VARCHAR(50) NOT NULL,
    action VARCHAR(50) NOT NULL,
    description TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create role_permissions junction table
CREATE TABLE role_permissions (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(role_id, permission_id)
);

-- Create users table
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    username VARCHAR(50) UNIQUE NOT NULL,
    email VARCHAR(100) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    full_name VARCHAR(100),
    role_id UUID NOT NULL REFERENCES roles(id),
    is_active BOOLEAN DEFAULT true,
    last_login TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create background_jobs table
CREATE TABLE background_jobs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(100) NOT NULL,
    description TEXT,
    job_type VARCHAR(20) NOT NULL CHECK (job_type IN ('HTTP', 'DATABASE', 'SCRIPT')),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'RUNNING', 'COMPLETED', 'FAILED', 'CANCELLED', 'DISABLED')),
    schedule VARCHAR(100) NOT NULL, -- Cron expression
    endpoint VARCHAR(500) NOT NULL, -- URL/path/script path
    method VARCHAR(10) DEFAULT 'GET', -- HTTP method for HTTP jobs
    headers JSONB, -- HTTP headers
    input_data JSONB, -- Input parameters/body
    timeout_seconds INTEGER DEFAULT 1800, -- 30 minutes default
    retry_count INTEGER DEFAULT 0,
    max_retries INTEGER DEFAULT 3,
    is_active BOOLEAN DEFAULT true,
    created_by UUID NOT NULL REFERENCES users(id),
    last_execution_at TIMESTAMP WITH TIME ZONE,
    next_execution_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    
    -- Unique constraint to prevent duplicate jobs
    CONSTRAINT unique_job_definition UNIQUE (name, schedule, endpoint, input_data)
);

-- Create job_executions table
CREATE TABLE job_executions (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    job_id UUID NOT NULL REFERENCES background_jobs(id) ON DELETE CASCADE,
    status VARCHAR(20) NOT NULL DEFAULT 'RUNNING' CHECK (status IN ('RUNNING', 'COMPLETED', 'FAILED', 'CANCELLED')),
    started_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    completed_at TIMESTAMP WITH TIME ZONE,
    duration BIGINT, -- in milliseconds
    result JSONB, -- execution result
    error_message TEXT,
    executed_by VARCHAR(100) DEFAULT 'background-job-service',
    retry_attempt INTEGER DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create job_logs table
CREATE TABLE job_logs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    execution_id UUID NOT NULL REFERENCES job_executions(id) ON DELETE CASCADE,
    level VARCHAR(10) NOT NULL CHECK (level IN ('DEBUG', 'INFO', 'WARN', 'ERROR')),
    message TEXT NOT NULL,
    metadata JSONB,
    timestamp TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create audit_logs table
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id UUID REFERENCES users(id),
    username VARCHAR(50),
    action VARCHAR(50) NOT NULL,
    resource_type VARCHAR(50) NOT NULL,
    resource_id UUID,
    old_values JSONB,
    new_values JSONB,
    metadata JSONB,
    ip_address VARCHAR(45),
    user_agent TEXT,
    success BOOLEAN DEFAULT true,
    error_message TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP WITH TIME ZONE
);

-- Create indexes for better performance
CREATE INDEX idx_users_username_active ON users(username) WHERE is_active = true;
CREATE INDEX idx_users_email_active ON users(email) WHERE is_active = true;
CREATE INDEX idx_users_role_id ON users(role_id);

CREATE INDEX idx_background_jobs_status_active ON background_jobs(status, is_active);
CREATE INDEX idx_background_jobs_created_by ON background_jobs(created_by);
CREATE INDEX idx_background_jobs_next_execution ON background_jobs(next_execution_at) WHERE is_active = true;
CREATE INDEX idx_background_jobs_schedule ON background_jobs(schedule) WHERE is_active = true;

CREATE INDEX idx_job_executions_job_id ON job_executions(job_id);
CREATE INDEX idx_job_executions_status ON job_executions(status);
CREATE INDEX idx_job_executions_started_at ON job_executions(started_at);

CREATE INDEX idx_job_logs_execution_id ON job_logs(execution_id);
CREATE INDEX idx_job_logs_level ON job_logs(level);
CREATE INDEX idx_job_logs_timestamp ON job_logs(timestamp);

CREATE INDEX idx_audit_logs_user_id ON audit_logs(user_id);
CREATE INDEX idx_audit_logs_username ON audit_logs(username);
CREATE INDEX idx_audit_logs_action ON audit_logs(action);
CREATE INDEX idx_audit_logs_resource_type ON audit_logs(resource_type);
CREATE INDEX idx_audit_logs_created_at ON audit_logs(created_at);
CREATE INDEX idx_audit_logs_success ON audit_logs(success);

CREATE INDEX idx_role_permissions_role_id ON role_permissions(role_id);
CREATE INDEX idx_role_permissions_permission_id ON role_permissions(permission_id);

-- Create triggers for updated_at columns
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ language 'plpgsql';

CREATE TRIGGER update_roles_updated_at BEFORE UPDATE ON roles
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_permissions_updated_at BEFORE UPDATE ON permissions
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_background_jobs_updated_at BEFORE UPDATE ON background_jobs
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_job_executions_updated_at BEFORE UPDATE ON job_executions
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Insert default roles
INSERT INTO roles (id, name, description, is_active) VALUES 
    ('550e8400-e29b-41d4-a716-446655440001', 'admin', 'System Administrator with full access', true),
    ('550e8400-e29b-41d4-a716-446655440002', 'user', 'Regular user with limited access', true),
    ('550e8400-e29b-41d4-a716-446655440003', 'viewer', 'View-only access', true);

-- Insert default permissions
INSERT INTO permissions (id, name, resource, action, description) VALUES 
    ('650e8400-e29b-41d4-a716-446655440001', 'jobs.create', 'jobs', 'create', 'Create background jobs'),
    ('650e8400-e29b-41d4-a716-446655440002', 'jobs.read', 'jobs', 'read', 'View background jobs'),
    ('650e8400-e29b-41d4-a716-446655440003', 'jobs.update', 'jobs', 'update', 'Update background jobs'),
    ('650e8400-e29b-41d4-a716-446655440004', 'jobs.delete', 'jobs', 'delete', 'Delete background jobs'),
    ('650e8400-e29b-41d4-a716-446655440005', 'jobs.execute', 'jobs', 'execute', 'Execute background jobs'),
    ('650e8400-e29b-41d4-a716-446655440006', 'users.create', 'users', 'create', 'Create users'),
    ('650e8400-e29b-41d4-a716-446655440007', 'users.read', 'users', 'read', 'View users'),
    ('650e8400-e29b-41d4-a716-446655440008', 'users.update', 'users', 'update', 'Update users'),
    ('650e8400-e29b-41d4-a716-446655440009', 'users.delete', 'users', 'delete', 'Delete users'),
    ('650e8400-e29b-41d4-a716-446655440010', 'roles.create', 'roles', 'create', 'Create roles'),
    ('650e8400-e29b-41d4-a716-446655440011', 'roles.read', 'roles', 'read', 'View roles'),
    ('650e8400-e29b-41d4-a716-446655440012', 'roles.update', 'roles', 'update', 'Update roles'),
    ('650e8400-e29b-41d4-a716-446655440013', 'roles.delete', 'roles', 'delete', 'Delete roles'),
    ('650e8400-e29b-41d4-a716-446655440014', 'executions.read', 'executions', 'read', 'View job executions'),
    ('650e8400-e29b-41d4-a716-446655440015', 'logs.read', 'logs', 'read', 'View job logs');

-- Assign all permissions to admin role
INSERT INTO role_permissions (role_id, permission_id) 
SELECT 
    '550e8400-e29b-41d4-a716-446655440001' as role_id,
    id as permission_id
FROM permissions;

-- Assign comprehensive job management permissions to user role
-- Users can now fully manage their own jobs including create, read, update, delete, execute
INSERT INTO role_permissions (role_id, permission_id) VALUES 
    ('550e8400-e29b-41d4-a716-446655440002', '650e8400-e29b-41d4-a716-446655440001'), -- jobs.create
    ('550e8400-e29b-41d4-a716-446655440002', '650e8400-e29b-41d4-a716-446655440002'), -- jobs.read  
    ('550e8400-e29b-41d4-a716-446655440002', '650e8400-e29b-41d4-a716-446655440003'), -- jobs.update
    ('550e8400-e29b-41d4-a716-446655440002', '650e8400-e29b-41d4-a716-446655440004'), -- jobs.delete
    ('550e8400-e29b-41d4-a716-446655440002', '650e8400-e29b-41d4-a716-446655440005'), -- jobs.execute
    ('550e8400-e29b-41d4-a716-446655440002', '650e8400-e29b-41d4-a716-446655440014'), -- executions.read
    ('550e8400-e29b-41d4-a716-446655440002', '650e8400-e29b-41d4-a716-446655440015'); -- logs.read

-- Assign read permissions to viewer role
INSERT INTO role_permissions (role_id, permission_id) VALUES 
    ('550e8400-e29b-41d4-a716-446655440003', '650e8400-e29b-41d4-a716-446655440002'), -- jobs.read
    ('550e8400-e29b-41d4-a716-446655440003', '650e8400-e29b-41d4-a716-446655440014'), -- executions.read
    ('550e8400-e29b-41d4-a716-446655440003', '650e8400-e29b-41d4-a716-446655440015'); -- logs.read

-- Seed default users (admin1, user1, viewer1) with bcrypt hash for password 'nghia123'
-- Hash generated by bcrypt for 'nghia123' (example, should be generated in Go):
-- $2a$10$wH8Qw1Qw1Qw1Qw1Qw1Qw1uQw1Qw1Qw1Qw1Qw1Qw1Qw1Qw1Qw1Qw1Qw1Q
-- Replace with real hash for production!
INSERT INTO users (id, username, email, password_hash, full_name, role_id, is_active, created_at, updated_at) VALUES
    ('660e8400-e29b-41d4-a716-446655440001', 'admin1', 'admin1@example.com', '$2a$10$GDDJmMxt4SKyTYEdQJMkjeG4GK4kz.adnwC5YXg4p7EJYx9xV1IgC', 'Admin One', '550e8400-e29b-41d4-a716-446655440001', true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('660e8400-e29b-41d4-a716-446655440002', 'user1', 'user1@example.com', '$2a$10$GDDJmMxt4SKyTYEdQJMkjeG4GK4kz.adnwC5YXg4p7EJYx9xV1IgC', 'User One', '550e8400-e29b-41d4-a716-446655440002', true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('660e8400-e29b-41d4-a716-446655440003', 'viewer1', 'viewer1@example.com', '$2a$10$GDDJmMxt4SKyTYEdQJMkjeG4GK4kz.adnwC5YXg4p7EJYx9xV1IgC', 'Viewer One', '550e8400-e29b-41d4-a716-446655440003', true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- Insert some sample jobs for testing
INSERT INTO background_jobs (
    id, name, description, job_type, schedule, endpoint, method, 
    input_data, created_by, next_execution_at
) VALUES 
    (
        uuid_generate_v4(),        'Daily Health Check',
        'Daily health check for external API',
        'HTTP',
        '0 9 * * *', -- Every day at 9 AM
        'https://httpbin.org/get',
        'GET',
        '{"source": "background-job-service"}',
        '660e8400-e29b-41d4-a716-446655440001',
        CURRENT_TIMESTAMP + INTERVAL '1 minute'
    ),
    (
        uuid_generate_v4(),        'Weekly Report Generation',
        'Generate weekly performance report',
        'HTTP',
        '0 8 * * 1', -- Every Monday at 8 AM
        'https://httpbin.org/post',
        'POST',
        '{"report_type": "weekly", "format": "json"}',
        '660e8400-e29b-41d4-a716-446655440001',
        CURRENT_TIMESTAMP + INTERVAL '2 minutes'
    );

-- Grant permissions
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO background_job_user;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO background_job_user;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO background_job_user;

-- Show summary
SELECT 'Database schema created successfully!' as status;
SELECT 'Default admin user: admin1 / nghia123' as admin_info;
SELECT 'Total roles: ' || COUNT(*) as role_count FROM roles;
SELECT 'Total permissions: ' || COUNT(*) as permission_count FROM permissions;
SELECT 'Total users: ' || COUNT(*) as user_count FROM users;
SELECT 'Total sample jobs: ' || COUNT(*) as job_count FROM background_jobs;
