create table project__script_record (
    project_id int not null,
    task_id int not null,
    slot int not null,
    expires_at_ms bigint not null,
    claimed int not null default 0,
    ciphertext longtext not null,
    primary key (project_id,task_id,slot),
    foreign key (project_id) references project(id) on delete cascade
);
create index script_expiry on project__script_record(expires_at_ms);
