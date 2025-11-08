# 🚀 Background Job Service

<div align="center">

![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?style=for-the-badge&logo=go)
![License](https://img.shields.io/badge/License-MIT-green?style=for-the-badge)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-15+-316192?style=for-the-badge&logo=postgresql)
![Redis](https://img.shields.io/badge/Redis-7+-DC382D?style=for-the-badge&logo=redis)

**Hệ thống quản lý và thực thi background jobs mạnh mẽ với kiến trúc microservice, hỗ trợ scheduling, monitoring và quản lý quyền truy cập RBAC**

[📖 Tài liệu](#-tài-liệu) • [🚀 Bắt đầu](#-bắt-đầu) • [📋 Tính năng](#-tính-năng-chính) • [🏗️ Kiến trúc](#️-kiến-trúc-hệ-thống) • [🔧 API](#-api-documentation)

</div>

---

## 📋 Mục lục

- [🌟 Tổng quan](#-tổng-quan)
- [✨ Tính năng chính](#-tính-năng-chính)
- [🏗️ Kiến trúc hệ thống](#️-kiến-trúc-hệ-thống)
- [📦 Cài đặt và chạy](#-cài-đặt-và-chạy)
- [⚙️ Cấu hình](#️-cấu-hình)
- [📡 API Documentation](#-api-documentation)
- [🔐 Xác thực và Phân quyền](#-xác-thực-và-phân-quyền)
- [📊 Monitoring & Logging](#-monitoring--logging)
- [🐳 Docker Deployment](#-docker-deployment)
- [🧪 Testing](#-testing)
- [📝 Database Schema](#-database-schema)
- [🤝 Đóng góp](#-đóng-góp)

---

## 🌟 Tổng quan

**Background Job Service** là một hệ thống quản lý background jobs toàn diện được xây dựng bằng **Go**, **PostgreSQL** và **Redis**. Hệ thống cung cấp khả năng lập lịch linh hoạt, theo dõi thời gian thực, quản lý quyền truy cập dựa trên vai trò (RBAC), và audit logging đầy đủ.

### 🎯 Use Cases

- **Scheduled API Calls**: Tự động gọi API theo lịch định kỳ
- **Data Synchronization**: Đồng bộ dữ liệu giữa các hệ thống
- **Report Generation**: Tạo báo cáo tự động
- **Database Maintenance**: Chạy các tác vụ bảo trì database
- **Script Execution**: Thực thi các script shell tự động
- **Task Automation**: Tự động hóa các tác vụ lặp lại

---

## ✨ Tính năng chính

### 🎯 Core Features

- ✅ **3 Loại Jobs**: HTTP requests, Database queries, Shell scripts
- ✅ **Cron Scheduling**: Lập lịch linh hoạt với cú pháp cron tiêu chuẩn
- ✅ **RBAC System**: Quản lý quyền truy cập dựa trên vai trò (Role-Based Access Control)
- ✅ **Real-time Monitoring**: Theo dõi trạng thái và logs theo thời gian thực
- ✅ **Audit Logging**: Ghi lại toàn bộ hoạt động của hệ thống
- ✅ **Job Execution Tracking**: Theo dõi chi tiết từng lần thực thi job
- ✅ **Retry Mechanism**: Tự động retry khi job thất bại
- ✅ **Ownership Control**: Người dùng chỉ quản lý jobs của chính họ
- ✅ **Job Protection**: Bảo vệ jobs đang chạy khỏi bị sửa đổi/xóa
- ✅ **JWT Authentication**: Xác thực an toàn với JSON Web Tokens
- ✅ **RESTful API**: API chuẩn REST với versioning
- ✅ **Docker Support**: Sẵn sàng deploy với Docker Compose

### 🔒 Security Features

- 🔐 JWT-based authentication
- 🛡️ Role-based access control (RBAC)
- 🔒 Password hashing với bcrypt
- 🚫 CORS protection
- 🔐 Security headers middleware
- 📝 Comprehensive audit trails
- 🔒 Ownership-based access control

---

## 🏗️ Kiến trúc hệ thống

### 📐 Kiến trúc tổng quan

```
┌─────────────────────────────────────────────────────────────────┐
│                    Background Job Service                        │
├─────────────────────────────────────────────────────────────────┤
│                                                                   │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │              🌐 Presentation Layer                        │  │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐   │  │
│  │  │ Controllers  │  │  Middleware  │  │    Routes     │   │  │
│  │  │              │  │              │  │               │   │  │
│  │  │ • Auth       │  │ • JWT Auth   │  │ • REST API    │   │  │
│  │  │ • Job        │  │ • RBAC       │  │ • Health      │   │  │
│  │  │ • User       │  │ • Ownership  │  │ • Monitoring  │   │  │
│  │  │ • Role       │  │ • Protection │  │               │   │  │
│  │  │ • Audit      │  │ • CORS       │  │               │   │  │
│  │  └──────────────┘  └──────────────┘  └──────────────┘   │  │
│  └──────────────────────────────────────────────────────────┘  │
│                                                                   │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │            🧠 Business Logic Layer                        │  │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐   │  │
│  │  │  Use Cases   │  │   Services   │  │    Domain    │   │  │
│  │  │              │  │              │  │              │   │  │
│  │  │ • JobUseCase │  │ • AuditSvc   │  │ • Entities   │   │  │
│  │  │ • UserUseCase│  │ • PermSvc    │  │ • Repos      │   │  │
│  │  └──────────────┘  └──────────────┘  └──────────────┘   │  │
│  └──────────────────────────────────────────────────────────┘  │
│                                                                   │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │         🏗️ Infrastructure Layer                          │  │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐   │  │
│  │  │  Scheduler   │  │   Database   │  │   External   │   │  │
│  │  │              │  │              │  │              │   │  │
│  │  │ • Cron       │  │ • PostgreSQL │  │ • HTTP Client │   │  │
│  │  │ • gocron     │  │ • GORM       │  │ • Executor   │   │  │
│  │  │ • Executor   │  │ • Redis      │  │ • Logger     │   │  │
│  │  └──────────────┘  └──────────────┘  └──────────────┘   │  │
│  └──────────────────────────────────────────────────────────┘  │
│                                                                   │
└─────────────────────────────────────────────────────────────────┘
```

### 🔄 Luồng hoạt động

#### 1. Job Creation Flow
```
User → API → Controller → UseCase → Repository → Database
                                      ↓
                                   Scheduler ← Job Created
```

#### 2. Job Execution Flow
```
Scheduler → Check Cron → Load Job → Execute → Log Result
                ↓                        ↓
            Redis Cache            Execution Repository
```

#### 3. Authentication Flow
```
Request → Auth Middleware → JWT Validation → Permission Check → Controller
```

---

## 📦 Cài đặt và chạy

### 📋 Yêu cầu hệ thống

- **Go**: 1.21 hoặc cao hơn
- **PostgreSQL**: 15+ 
- **Redis**: 7+
- **Docker** (tùy chọn): 20.10+

### 🚀 Cài đặt nhanh với Docker

```bash
# Clone repository
git clone <repository-url>
cd BackgroundJobService

# Chạy với Docker Compose
docker-compose up -d

# Kiểm tra health
curl http://localhost:8080/health
```

### 🔧 Cài đặt thủ công

#### 1. Cài đặt dependencies

```bash
# Cài đặt Go dependencies
go mod download

# Hoặc
go mod tidy
```

#### 2. Cấu hình Database

```bash
# Tạo database
createdb background_job_service

# Chạy schema
psql background_job_service < database_schema.sql
```

#### 3. Cấu hình Environment Variables

Tạo file `.env`:

```env
# Server Configuration
SERVER_PORT=8080
GIN_MODE=release

# Database Configuration
DB_HOST=localhost
DB_PORT=5432
DB_NAME=background_job_service
DB_USER=postgres
DB_PASSWORD=your_password
DB_SSL_MODE=disable

# Redis Configuration
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_PASSWORD=

# JWT Configuration
JWT_SECRET=your-super-secret-jwt-key-here-make-it-long-and-random
JWT_EXPIRY=24h

# Logger Configuration
LOG_LEVEL=info
LOG_FILE=logs/app.log
```

#### 4. Chạy ứng dụng

```bash
# Build
go build -o bin/server ./cmd/server

# Chạy
./bin/server

# Hoặc chạy trực tiếp
go run ./cmd/server/main.go
```

### 🧪 Kiểm tra cài đặt

```bash
# Health check
curl http://localhost:8080/health

# Expected response:
# {"status":"ok","service":"background-job-service"}
```

---

## ⚙️ Cấu hình

### 📝 Environment Variables

| Biến | Mô tả | Mặc định | Bắt buộc |
|------|-------|----------|----------|
| `SERVER_PORT` | Port cho HTTP server | `8080` | ❌ |
| `DB_HOST` | PostgreSQL host | `localhost` | ❌ |
| `DB_PORT` | PostgreSQL port | `5432` | ❌ |
| `DB_NAME` | Database name | `background_job_service` | ❌ |
| `DB_USER` | Database user | `postgres` | ❌ |
| `DB_PASSWORD` | Database password | - | ✅ |
| `REDIS_HOST` | Redis host | `localhost` | ❌ |
| `REDIS_PORT` | Redis port | `6379` | ❌ |
| `JWT_SECRET` | JWT secret key | - | ✅ |
| `JWT_EXPIRY` | JWT expiry time | `24h` | ❌ |
| `LOG_LEVEL` | Log level (debug/info/warn/error) | `info` | ❌ |
| `LOG_FILE` | Log file path | `logs/app.log` | ❌ |

### 🔐 Default Users

Sau khi chạy `database_schema.sql`, các user mặc định:

| Username | Password | Role | Permissions |
|----------|----------|------|-------------|
| `admin1` | `nghia123` | admin | Tất cả quyền |
| `user1` | `nghia123` | user | Quản lý jobs của mình |
| `viewer1` | `nghia123` | viewer | Chỉ xem |

> ⚠️ **Lưu ý**: Đổi mật khẩu mặc định trong môi trường production!

---

## 📡 API Documentation

### 🔑 Authentication

#### Login
```http
POST /api/v1/auth/login
Content-Type: application/json

{
  "username": "admin1",
  "password": "nghia123"
}
```

**Response:**
```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "user": {
    "id": "660e8400-e29b-41d4-a716-446655440001",
    "username": "admin1",
    "email": "admin1@example.com",
    "role": "admin"
  }
}
```

#### Register
```http
POST /api/v1/auth/register
Content-Type: application/json

{
  "username": "newuser",
  "email": "newuser@example.com",
  "password": "password123",
  "full_name": "New User"
}
```

### 📋 Jobs Management

#### Tạo Job
```http
POST /api/v1/jobs
Authorization: Bearer <token>
Content-Type: application/json

{
  "name": "Daily Health Check",
  "description": "Check API health daily",
  "job_type": "HTTP",
  "schedule": "0 9 * * *",
  "endpoint": "https://httpbin.org/get",
  "method": "GET",
  "headers": {
    "Content-Type": "application/json"
  },
  "input_data": {
    "source": "background-job-service"
  },
  "timeout_seconds": 30,
  "max_retries": 3
}
```

#### Lấy danh sách Jobs
```http
GET /api/v1/jobs?page=1&limit=10&status=RUNNING
Authorization: Bearer <token>
```

#### Lấy Job theo ID
```http
GET /api/v1/jobs/{id}
Authorization: Bearer <token>
```

#### Cập nhật Job
```http
PUT /api/v1/jobs/{id}
Authorization: Bearer <token>
Content-Type: application/json

{
  "name": "Updated Job Name",
  "schedule": "0 10 * * *",
  "is_active": true
}
```

#### Xóa Job
```http
DELETE /api/v1/jobs/{id}
Authorization: Bearer <token>
```

#### Thực thi Job thủ công
```http
POST /api/v1/jobs/{id}/execute
Authorization: Bearer <token>
```

#### Lấy lịch sử thực thi
```http
GET /api/v1/jobs/{id}/executions?page=1&limit=20
Authorization: Bearer <token>
```

### 👥 Users Management

```http
# Lấy danh sách users
GET /api/v1/users
Authorization: Bearer <token>

# Tạo user
POST /api/v1/users
Authorization: Bearer <token>
Content-Type: application/json

{
  "username": "newuser",
  "email": "newuser@example.com",
  "password": "password123",
  "full_name": "New User",
  "role_id": "550e8400-e29b-41d4-a716-446655440002"
}

# Cập nhật user
PUT /api/v1/users/{id}
Authorization: Bearer <token>

# Xóa user
DELETE /api/v1/users/{id}
Authorization: Bearer <token>
```

### 🎭 Roles Management

```http
# Lấy danh sách roles
GET /api/v1/roles
Authorization: Bearer <token>

# Tạo role
POST /api/v1/roles
Authorization: Bearer <token>
Content-Type: application/json

{
  "name": "operator",
  "description": "Operator role",
  "is_active": true
}
```

### 📊 Monitoring

```http
# Thống kê jobs
GET /api/v1/monitoring/stats
Authorization: Bearer <token>

# Jobs đang chạy
GET /api/v1/monitoring/running-jobs
Authorization: Bearer <token>

# Health check
GET /api/v1/monitoring/health
Authorization: Bearer <token>
```

### 📝 Audit Logs

```http
# Lấy audit logs
GET /api/v1/audit/logs?page=1&limit=50&action=CREATE
Authorization: Bearer <token>

# Thống kê audit
GET /api/v1/audit/statistics
Authorization: Bearer <token>
```

---

## 🔐 Xác thực và Phân quyền

### 🔑 JWT Authentication

Tất cả API endpoints (trừ `/health` và `/auth/login`, `/auth/register`) đều yêu cầu JWT token trong header:

```http
Authorization: Bearer <your-jwt-token>
```

### 🎭 RBAC Permissions

Hệ thống sử dụng Role-Based Access Control với các permissions:

| Permission | Resource | Action | Mô tả |
|------------|----------|--------|-------|
| `jobs.create` | jobs | create | Tạo background jobs |
| `jobs.read` | jobs | read | Xem background jobs |
| `jobs.update` | jobs | update | Cập nhật background jobs |
| `jobs.delete` | jobs | delete | Xóa background jobs |
| `jobs.execute` | jobs | execute | Thực thi background jobs |
| `users.*` | users | * | Quản lý users |
| `roles.*` | roles | * | Quản lý roles |
| `executions.read` | executions | read | Xem job executions |
| `logs.read` | logs | read | Xem job logs |
| `audit.read` | audit | read | Xem audit logs |

### 👥 Default Roles

- **admin**: Tất cả quyền
- **user**: Quản lý jobs của mình (create, read, update, delete, execute)
- **viewer**: Chỉ xem (read-only)

### 🔒 Ownership Control

- Users chỉ có thể quản lý jobs do chính họ tạo
- Admin có thể quản lý tất cả jobs
- Jobs đang chạy không thể bị sửa đổi hoặc xóa

---

## 📊 Monitoring & Logging

### 📈 Job Statistics

API `/api/v1/monitoring/stats` cung cấp:
- Tổng số jobs
- Jobs theo trạng thái
- Jobs theo loại
- Thống kê executions
- Tỷ lệ thành công/thất bại

### 📝 Logging

Hệ thống sử dụng **Zap logger** với các levels:
- `DEBUG`: Thông tin debug chi tiết
- `INFO`: Thông tin hoạt động bình thường
- `WARN`: Cảnh báo
- `ERROR`: Lỗi

Logs được ghi vào:
- Console (stdout)
- File: `logs/app.log`

### 🔍 Audit Logging

Tất cả operations được ghi vào audit logs:
- User actions (create, update, delete)
- Job executions
- Authentication events
- Permission changes

---

## 🐳 Docker Deployment

### 🚀 Quick Start

```bash
# Build và chạy tất cả services
docker-compose up -d

# Xem logs
docker-compose logs -f app

# Dừng services
docker-compose down

# Dừng và xóa volumes
docker-compose down -v
```

### 📦 Services

- **app**: Background Job Service (port 8080)
- **postgres**: PostgreSQL database (port 5432)
- **redis**: Redis cache (port 6379)

### 🔧 Customization

Chỉnh sửa `docker-compose.yml` để thay đổi:
- Ports
- Environment variables
- Volume mounts
- Resource limits

---

## 🧪 Testing

### 📋 Postman Collection

Import file `BackgroundJobService_Postman_Collection.json` vào Postman để test API.

### 🧪 Manual Testing

```bash
# 1. Login
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin1","password":"nghia123"}'

# 2. Lưu token
export TOKEN="<token-from-response>"

# 3. Tạo job
curl -X POST http://localhost:8080/api/v1/jobs \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Test Job",
    "job_type": "HTTP",
    "schedule": "*/5 * * * *",
    "endpoint": "https://httpbin.org/get"
  }'

# 4. Lấy danh sách jobs
curl -X GET http://localhost:8080/api/v1/jobs \
  -H "Authorization: Bearer $TOKEN"
```

---

## 📝 Database Schema

### 📊 Tables

- **users**: Quản lý users
- **roles**: Định nghĩa roles
- **permissions**: Định nghĩa permissions
- **role_permissions**: Junction table cho role-permission mapping
- **background_jobs**: Lưu trữ job definitions
- **job_executions**: Lưu trữ execution history
- **job_logs**: Chi tiết logs cho mỗi execution
- **audit_logs**: Audit trail cho tất cả operations

### 🔗 Relationships

```
users ──┬──> roles
        └──> background_jobs (created_by)
              └──> job_executions
                    └──> job_logs
```

Xem chi tiết trong `database_schema.sql`.

---

## 🛠️ Tech Stack

### 🎯 Core Technologies

- **Go 1.21+**: Programming language
- **Gin**: HTTP web framework
- **GORM**: ORM for database operations
- **PostgreSQL**: Primary database
- **Redis**: Caching and job state management
- **gocron**: Cron job scheduler
- **Zap**: Structured logging
- **JWT**: Authentication

### 📦 Key Dependencies

```go
github.com/gin-gonic/gin          // Web framework
github.com/go-co-op/gocron        // Cron scheduler
github.com/golang-jwt/jwt/v5      // JWT authentication
github.com/redis/go-redis/v9      // Redis client
gorm.io/gorm                      // ORM
go.uber.org/zap                    // Logger
```

---

## 🔄 Job Types

### 🌐 HTTP Jobs

Thực thi HTTP requests:

```json
{
  "job_type": "HTTP",
  "endpoint": "https://api.example.com/webhook",
  "method": "POST",
  "headers": {
    "Authorization": "Bearer token",
    "Content-Type": "application/json"
  },
  "input_data": {
    "key": "value"
  }
}
```

### 🗄️ Database Jobs

Thực thi SQL queries (sắp tới):

```json
{
  "job_type": "DATABASE",
  "endpoint": "SELECT * FROM users WHERE created_at > NOW() - INTERVAL '1 day'",
  "input_data": {}
}
```

### 📜 Script Jobs

Thực thi shell scripts (sắp tới):

```json
{
  "job_type": "SCRIPT",
  "endpoint": "/path/to/script.sh",
  "input_data": {
    "args": ["arg1", "arg2"]
  }
}
```

---

## 📅 Cron Schedule Examples

| Expression | Mô tả |
|------------|-------|
| `*/5 * * * *` | Mỗi 5 phút |
| `0 * * * *` | Mỗi giờ |
| `0 9 * * *` | 9:00 AM mỗi ngày |
| `0 9 * * 1` | 9:00 AM mỗi thứ 2 |
| `0 0 1 * *` | 00:00 ngày đầu mỗi tháng |
| `0 0 * * 0` | 00:00 mỗi Chủ nhật |

Xem thêm: [Cron Expression Guide](https://crontab.guru/)

---

## 🚨 Error Handling

Hệ thống trả về lỗi theo format chuẩn:

```json
{
  "error": "Error message",
  "code": "ERROR_CODE",
  "details": {}
}
```

### Common Error Codes

- `UNAUTHORIZED`: Chưa đăng nhập hoặc token không hợp lệ
- `FORBIDDEN`: Không có quyền truy cập
- `NOT_FOUND`: Resource không tồn tại
- `BAD_REQUEST`: Request không hợp lệ
- `INTERNAL_ERROR`: Lỗi server

---

## 🔧 Development

### 📁 Project Structure

```
BackgroundJobService/
├── cmd/
│   └── server/
│       └── main.go              # Application entry point
├── internal/
│   ├── config/                 # Configuration management
│   ├── domain/                 # Domain layer
│   │   ├── entities/           # Domain entities
│   │   ├── repositories/       # Repository interfaces
│   │   ├── services/           # Domain services
│   │   └── usecases/           # Use cases
│   ├── infrastructure/         # Infrastructure layer
│   │   ├── database/           # Database implementations
│   │   ├── redis/              # Redis client
│   │   ├── scheduler/          # Job scheduler
│   │   └── logger/              # Logger
│   └── presentation/           # Presentation layer
│       ├── controllers/        # HTTP controllers
│       ├── middleware/         # HTTP middleware
│       ├── routes/             # Route definitions
│       └── dto/                # Data transfer objects
├── database_schema.sql          # Database schema
├── docker-compose.yml           # Docker Compose config
├── Dockerfile                   # Docker image definition
├── go.mod                       # Go modules
└── README.md                    # This file
```

### 🏃 Running in Development

```bash
# Set environment
export GIN_MODE=debug
export LOG_LEVEL=debug

# Run
go run ./cmd/server/main.go
```

---

## 🤝 Đóng góp

Contributions are welcome! Please follow these steps:

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

---

## 📄 License

This project is licensed under the MIT License.

---

## 👨‍💻 Author

**Đỗ Ngọc Nghĩa**

- 📧 Email: [dnghia9119@gmail.com](mailto:dnghia9119@gmail.com)
- 🌐 Website: [dnnghia.vercel.app](https://dnnghia.vercel.app)

---

## 🙏 Acknowledgments

- [Gin Web Framework](https://gin-gonic.com/)
- [gocron](https://github.com/go-co-op/gocron)
- [GORM](https://gorm.io/)
- [Zap Logger](https://github.com/uber-go/zap)

---

<div align="center">

**⭐ Nếu project này hữu ích, hãy star nó! ⭐**

Made with ❤️ using Go

</div>
