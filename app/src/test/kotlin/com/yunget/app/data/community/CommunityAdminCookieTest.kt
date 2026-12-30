package com.yunget.app.data.community

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.util.Base64

class CommunityAdminCookieTest {
    private fun fakeJwt(payloadJson: String): String {
        val enc = Base64.getUrlEncoder().withoutPadding()
        val h = enc.encodeToString("""{"alg":"RS256","typ":"JWT"}""".toByteArray(Charsets.UTF_8))
        val p = enc.encodeToString(payloadJson.toByteArray(Charsets.UTF_8))
        return "$h.$p.sig"
    }

    @Test
    fun extractsCfAuthorizationAndParsesExpiry() {
        val jwt = fakeJwt("""{"email":"dev@example.com","exp":1900000000}""")
        val header = "__Host-yunget-community=abc; CF_Authorization=$jwt; other=1"
        assertEquals(jwt, NativeCommunityClient.extractCookieValue(header, "CF_Authorization"))
        assertEquals(1900000000L, NativeCommunityClient.parseJwtExpiryEpochSec(jwt))
    }

    @Test
    fun returnsNullOnMissingOrMalformedJwt() {
        assertNull(NativeCommunityClient.extractCookieValue("foo=bar", "CF_Authorization"))
        assertNull(NativeCommunityClient.parseJwtExpiryEpochSec("not-a-jwt"))
        assertNull(NativeCommunityClient.parseJwtExpiryEpochSec(fakeJwt("""{"email":"dev@example.com"}""")))
    }
}
