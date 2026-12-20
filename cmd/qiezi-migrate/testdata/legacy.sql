-- Final V2 tables from the Java service, excluding the dropped dateNum table.
CREATE TABLE qiezi.host
(
    id     INT auto_increment NOT NULL,
    `key`  CHAR(32)     NOT NULL COMMENT 'key，用于标识',
    secret char(32)     NOT NULL COMMENT '密钥',
    name   varchar(100) NOT NULL COMMENT '网站名',
    host   varchar(100) NOT NULL COMMENT '网站域名（不含http前缀以及路径）',
    pv     INT UNSIGNED DEFAULT 0 NOT NULL,
    uv     INT UNSIGNED DEFAULT 0 NOT NULL,
    CONSTRAINT host_pk PRIMARY KEY (id)
) ENGINE=InnoDB
DEFAULT CHARSET=utf8mb4
COLLATE=utf8mb4_0900_ai_ci
COMMENT='host表，记录某个站点总的pv,uv数据';
CREATE UNIQUE INDEX host_key_IDX USING BTREE ON qiezi.host (`key`);

CREATE TABLE qiezi.detail_page
(
    id     INT auto_increment NOT NULL,
    hostId INT NOT NULL COMMENT 'hostId',
    path   varchar(100) NOT NULL COMMENT '页面路径',
    pv     INT UNSIGNED DEFAULT 0 NOT NULL,
    uv     INT UNSIGNED DEFAULT 0 NOT NULL,
    CONSTRAINT detail_page_pk PRIMARY KEY (id)
) ENGINE=InnoDB
DEFAULT CHARSET=utf8mb4
COLLATE=utf8mb4_0900_ai_ci
COMMENT='detail表，记录细分页面pv/uv';
CREATE INDEX detail_page_host_id_IDX USING BTREE ON qiezi.detail_page(`hostId`,`path`(20));


CREATE TABLE qiezi.host_day (
    id     INT auto_increment NOT NULL,
	hostId int NOT NULL COMMENT 'host表主键',
	dayNum INT NOT NULL COMMENT '日期：20200202',
	uv INT NOT NULL,
	pv int NOT NULL,
	CONSTRAINT host_day_pk PRIMARY KEY (id)
)
ENGINE=InnoDB
DEFAULT CHARSET=utf8mb4
COLLATE=utf8mb4_0900_ai_ci
COMMENT='整站，日 uv/pv记录';
CREATE UNIQUE INDEX host_day_key_IDX USING BTREE ON qiezi.host_day (hostId,dayNum);


CREATE TABLE qiezi.detail_page_day (
    id     INT auto_increment NOT NULL,
	detailPageId int NOT NULL COMMENT 'detail_page主键',
	dayNum INT NOT NULL COMMENT '日期：20200202',
	uv INT NOT NULL,
	pv int NOT NULL,
	CONSTRAINT detail_page_day_pk PRIMARY KEY (id)
)
ENGINE=InnoDB
DEFAULT CHARSET=utf8mb4
COLLATE=utf8mb4_0900_ai_ci
COMMENT='具体页面，日 uv/pv记录';
CREATE UNIQUE INDEX detail_page_day_key_IDX USING BTREE ON qiezi.detail_page_day(detailPageId,dayNum);

INSERT INTO host VALUES
(7,'aBCdef0123456789abcdef0123456789','fEDcba9876543210fedcba9876543210','茄子🍆','example.org',12,6),
(32,'test','second','第二站','example.org',9,4);
INSERT INTO detail_page VALUES
(42,7,'/a',8,5),(45,7,'/b',4,2),
(51,32,'/post/qiezi_statistic.js',5,3),(72,32,'/post/qiezi_statistic.min.js',4,2),
(73,32,'/a',0,0);
INSERT INTO host_day (hostId,dayNum,pv,uv) VALUES
(7,20240228,7,3),(7,20240229,5,3),(32,20240229,9,4);
INSERT INTO detail_page_day (detailPageId,dayNum,pv,uv) VALUES
(42,20240228,4,2),(42,20240229,4,3),(45,20240228,3,1),(45,20240229,1,1),
(51,20240229,5,3),(72,20240229,4,2);
