create table project__host_audit (
    project_id int not null,
    task_id int not null,
    host_index int not null,
    started_ms bigint not null,
    outcome varchar(20) not null,
    instance_id varchar(255) not null,
    search_text text not null,
    summary longtext not null,
    steps longtext not null,
    primary key (project_id, task_id, host_index),
    foreign key (project_id) references project(id) on delete cascade
);
create index host_audit_time on project__host_audit(project_id, started_ms, task_id);
create index host_audit_instance on project__host_audit(project_id, instance_id);
