using Xunit;

namespace PurpleDisc.Tests;

public class SignatureTests
{
    // The runtime's own CoreLib carries Microsoft's embedded Authenticode signature; the test
    // assembly, built here, carries none.
    [Fact]
    public void SignerReadsTheSigningCertificate()
    {
        Assert.Contains("Microsoft", Signature.Signer(typeof(object).Assembly.Location));
        Assert.Null(Signature.Signer(typeof(SignatureTests).Assembly.Location));
    }
}
