create table rocky_feed (
    id int primary key,
    revision int not null,
    payload text not null
);
insert into rocky_feed(id,revision,payload) values(1,0,'{}');

create table rocky_advisory (
    advisory varchar(64) not null,
    major int not null,
    severity varchar(20) not null,
    published bigint not null,
    search_text longtext not null,
    summary longtext not null,
    payload longtext not null,
    primary key(advisory,major)
);
create index rocky_published on rocky_advisory(published);
