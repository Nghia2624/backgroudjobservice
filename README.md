# Background Job Service

Hệ thống quản lý và thực thi background jobs với kiến trúc microservice, hỗ trợ scheduling, monitoring và quản lý quyền truy cập RBAC.

## 📋 Mục lục
- [Tổng quan](#-tổng-quan)
- [Kiến trúc hệ thống](#️-kiến-trúc-hệ-thống)
- [Luồng hoạt động](#-luồng-hoạt-động)
- [Tính năng chính](#-tính-năng-chính)
- [Cài đặt và chạy](#-cài-đặt-và-chạy)
- [API Documentation](#-api-documentation)
- [Cấu hình](#️-cấu-hình)
- [Monitoring & Logging](#-monitoring--logging)

## 🌟 Tổng quan

Background Job Service là một hệ thống quản lý background jobs mạnh mẽ được xây dựng với Go, PostgreSQL và Redis. Hệ thống hỗ trợ:

- **3 loại jobs**: HTTP requests, Database queries, Shell scripts
- **Cron scheduling**: Lập lịch linh hoạt với cú pháp cron
- **RBAC system**: Quản lý quyền truy cập dựa trên vai trò
- **Real-time monitoring**: Theo dõi trạng thái và logs theo thời gian thực
- **Audit logging**: Ghi lại toàn bộ hoạt động của hệ thống

## 🏗️ Kiến trúc hệ thống

```
┌─────────────────────────────────────────────────────────────┐
│                    Background Job Service                    │
├─────────────────────────────────────────────────────────────┤
│                  🌐 Presentation Layer                      │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────────────────────┐ │
│  │ Controllers │ │ Middleware  │ │        Routes           │ │
│  │             │ │             │ │                         │ │
│  │ • Auth      │ │ • JWT Auth  │ │ • REST API Endpoints    │ │
│  │ • Job       │ │ • RBAC      │ │ • Health Check          │ │
│  │ • User      │ │ • Ownership │ │ • Swagger Docs          │ │
│  │ • Role      │ │ • Protection│ │                         │ │
│  │ • Audit     │ │ • CORS      │ │                         │ │
│  └─────────────┘ └─────────────┘ └─────────────────────────┘ │
├─────────────────────────────────────────────────────────────┤
│                   🧠 Business Logic Layer                   │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────────────────────┐ │
│  │  Use Cases  │ │  Services   │ │       Domain            │ │
│  │             │ │             │ │                         │ │
│  │ • JobUseCase│ │ • AuditSvc  │ │ • Job Entity            │ │
│  │ • UserUse   │ │ • PermSvc   │ │ • User Entity           │ │
│  │   Case      │ │             │ │ • Role Entity           │ │
│  └─────────────┘ └─────────────┘ └─────────────────────────┘ │
├─────────────────────────────────────────────────────────────┤
│                🏗️ Infrastructure Layer                     │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────────────────────┐ │
│  │  Scheduler  │ │  Database   │ │       External          │ │
│  │             │ │             │ │                         │ │
│  │ • Cron      │ │ • PostgreSQL│ │ • HTTP Clients          │ │
│  │ • gocron    │ │ • GORM      │ │ • Shell Executor        │ │
│  │ • Executor  │ │ • Redis     │ │ • Logger (Zap)          │ │
│  └─────────────┘ └─────────────┘ └─────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
