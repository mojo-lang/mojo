package org.mojolang.mojo.core;

import com.google.protobuf.DescriptorProtos.FileDescriptorProto;
import java.nio.charset.StandardCharsets;
import java.util.List;
import org.junit.jupiter.api.Test;
import org.springframework.core.ParameterizedTypeReference;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.mock.http.MockHttpInputMessage;

import static org.junit.jupiter.api.Assertions.*;

class JsonHttpMessageConverterTest {
    private final JsonHttpMessageConverter converter = new JsonHttpMessageConverter();

    @SuppressWarnings("unchecked")
    private <T> T read(ParameterizedTypeReference<T> type, String json) throws Exception {
        return (T) converter.read(type.getType(), null,
                new MockHttpInputMessage(json.getBytes(StandardCharsets.UTF_8)));
    }

    @Test
    void protobufEnvelopePreservesDataAndErrors() throws Exception {
        var result = new ParameterizedTypeReference<Result<FileDescriptorProto>>() {};
        var ok = read(result, "{\"data\":{\"name\":\"示例\",\"futureField\":42}}");
        assertEquals("示例", ok.getData().getName());
        var error = read(result, "{\"code\":\"service.auth.403\",\"message\":\"denied\",\"data\":null}");
        assertEquals(403, error.getCode());
        assertEquals("denied", error.getMessage());
        assertNull(error.getData());
        assertThrows(HttpMessageNotReadableException.class, () -> read(result, "{\"code\":\"invalid\"}"));
    }

    @Test
    void protobufPageAndUnwrappedList() throws Exception {
        var pageType = new ParameterizedTypeReference<Pagination<FileDescriptorProto>>() {};
        var page = read(pageType, "{\"totalCount\":2,\"nextPageToken\":\"t\",\"data\":[{\"name\":\"a\"}]}");
        assertEquals("a", page.getData().get(0).getName());
        assertEquals(2, page.getTotalCount());
        assertEquals("t", page.getNextPageToken());
        assertTrue(read(pageType, "{\"data\":[]}").getData().isEmpty());
        var list = read(new ParameterizedTypeReference<List<FileDescriptorProto>>() {}, "[{\"name\":\"b\"}]");
        assertEquals("b", list.get(0).getName());
    }

    @Test
    void ordinaryAndNestedGenericTypesStillUseJson() throws Exception {
        var result = read(new ParameterizedTypeReference<Result<String>>() {}, "{\"data\":\"ok\"}");
        assertEquals("ok", result.getData());
        var nested = read(new ParameterizedTypeReference<List<List<String>>>() {}, "[[\"v\"]]");
        assertEquals(List.of(List.of("v")), nested);
    }
}
