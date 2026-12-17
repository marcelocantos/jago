// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.beans.Introspector;
import java.util.*;
import javax.xml.namespace.QName;
import org.glassfish.jaxb.runtime.v2.model.runtime.*;
import org.glassfish.jaxb.runtime.v2.runtime.JAXBContextImpl;

// Only loaded for the measured JAXB provider. Resolve the actual property
// order, names and inherited accessors, independently of Hibernate's order.
public class XmlRead implements ReadWitness.XmlMapper {
    static String local(QName name) {
        ReadWitness.require(name!=null && name.getNamespaceURI().isEmpty() &&
            name.getLocalPart().matches("[A-Za-z_][A-Za-z0-9_.-]*"),"unsupported JAXB name "+name);
        return name.getLocalPart();
    }

    static List<ReadWitness.XmlField> fields(ReadWitness witness,RuntimeClassInfo bean,List<Class<?>> types) throws Exception {
        var result=new ArrayList<ReadWitness.XmlField>();
        var type=types.getFirst();
        var getters=witness.getters(type);
        var hierarchy=new ArrayDeque<RuntimeClassInfo>();
        for (var b=bean;b!=null;b=b.getBaseClass()) hierarchy.push(b);
        for (var level:hierarchy) {
            for (var p:level.getProperties()) {
                ReadWitness.require(p instanceof RuntimeElementPropertyInfo,"unsupported JAXB property "+p.getName());
                var element=(RuntimeElementPropertyInfo)p;
                ReadWitness.require(element.getTypes().size()==1 && element.getAdapter()==null &&
                    !element.isValueList() && element.getXmlName()==null,"unsupported JAXB mapping "+p.getName());
                var value=element.getTypes().getFirst();
                ReadWitness.require(!value.isNillable() && value.getDefaultValue()==null,"unsupported JAXB null policy");
                var method=Arrays.stream(Introspector.getBeanInfo(type).getPropertyDescriptors())
                    .filter(d->d.getName().equals(p.getName())).findFirst().orElseThrow().getReadMethod();
                var key=getters.entrySet().stream().filter(e->e.getValue().equals(method))
                    .map(Map.Entry::getKey).findFirst().orElseThrow(()->new UnsupportedOperationException("unmapped JAXB getter "+p.getName()));
                List<ReadWitness.XmlField> children=List.of();
                if (p.isCollection()) {
                    ReadWitness.require(types.size()>1 && value.getTarget().getType()==types.get(1) &&
                        value.getTarget() instanceof RuntimeClassInfo && method.getReturnType()==List.class,
                        "unsupported JAXB collection "+p.getName());
                    children=fields(witness,(RuntimeClassInfo)value.getTarget(),types.subList(1,types.size()));
                } else {
                    ReadWitness.require(Set.of(Integer.class,Long.class,Boolean.class,String.class).contains(method.getReturnType())
                        && value.getTarget().getType()==method.getReturnType(),"unsupported JAXB scalar "+p.getName());
                }
                result.add(new ReadWitness.XmlField(local(value.getTagName()),key,ReadWitness.owner(method.getDeclaringClass())+"#"+ReadWitness.key(method),children));
            }
        }
        ReadWitness.require(!result.isEmpty(),"empty JAXB type "+type.getName());
        return result;
    }

    public ReadWitness.Xml describe(ReadWitness witness,List<Class<?>> types,boolean first) throws Exception {
        var root=types.getFirst();
        for (var type:types) for (var c=type;c!=Object.class;c=c.getSuperclass()) {
            ReadWitness.require(c.getPackage().getDeclaredAnnotations().length==0,"JAXB package customization");
            for (var m:c.getDeclaredMethods())
                ReadWitness.require(!Set.of("beforeMarshal","afterMarshal").contains(m.getName()),"JAXB callback "+m.getName());
        }
        var ctx=jakarta.xml.bind.JAXBContext.newInstance(root);
        ReadWitness.require(ctx.getClass()==JAXBContextImpl.class,"unrecognised JAXB context");
        var model=(JAXBContextImpl)ctx;
        var bean=model.getRuntimeTypeInfoSet().beans().get(root);
        var props=fields(witness,bean,types);
        ReadWitness.require(props.size()==1 && !props.getFirst().children().isEmpty(),"expected JAXB list wrapper");
        return new ReadWitness.Xml(local(model.getElementName(root)),props.getFirst(),first);
    }
}
