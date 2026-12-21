create table project__rocky_daily (
    project_id int primary key,
    revision int not null,
    payload longtext not null,
    report longtext not null,
    foreign key (project_id) references project(id) on delete cascade
);
