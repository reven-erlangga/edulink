//! EduLink Access service library: RBAC management for foundations.
//!
//! Exposes Rocket app wiring and the access feature domain so integration tests
//! can instantiate the full stack.
//!
//! # Default roles
//!
//! - `student` — can view own data, attend classes, submit attendance voice
//! - `teacher` — can manage classes, subjects, take attendance, upload materials
//! - `parent` — can view child's data, attendance history, school announcements
//! - `owner` — foundation administrator; full RBAC management, organization settings
//!
//! # Architecture
//!
//! This library separates concerns into:
//! - **domain** — role/permission entities, validation, and business rules
//! - **application** — use cases: assign/revoke roles, list users by role, check permissions
//! - **api** — Rocket HTTP endpoints for role and permission management
//! - **infrastructure** — PostgreSQL repositories, JWT validation, password hashing
//! - **api/guards** — Rocket guards for role/permission checks on endpoint

pub mod features;
#[allow(unused_imports)]
pub mod config;
pub mod error;
