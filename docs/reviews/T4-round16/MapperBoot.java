package audit.mybatis;

import javax.sql.DataSource;
import org.apache.ibatis.annotations.*;
import org.mybatis.spring.boot.autoconfigure.MybatisAutoConfiguration;
import org.springframework.boot.autoconfigure.AutoConfigurationPackage;
import org.springframework.context.annotation.*;

@Configuration(proxyBeanMethods=false)
@AutoConfigurationPackage
@org.springframework.boot.autoconfigure.ImportAutoConfiguration(MybatisAutoConfiguration.class)
public class MapperBoot {
    @Bean DataSource source() {
        var ds=new org.h2.jdbcx.JdbcDataSource();
        ds.setURL("jdbc:h2:mem:mapper");
        return ds;
    }
    public static void main(String[] args) {
        try(var ctx=new AnnotationConfigApplicationContext(MapperBoot.class)) {
            System.out.println("MAPPER "+ctx.getBean(OnlyMapper.class).answer());
        }
    }
}
@Mapper interface OnlyMapper { @Select("SELECT 16") int answer(); }
