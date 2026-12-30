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

    // A dev build (unsigned) starts any checked installer; a signed one only its own publisher's.
    [Fact]
    public void InstallerAcceptance()
    {
        Assert.True(Signature.AcceptsInstaller(null, null));
        Assert.True(Signature.AcceptsInstaller(null, "CN=Other"));
        Assert.True(Signature.AcceptsInstaller("CN=Me", "CN=Me"));
        Assert.False(Signature.AcceptsInstaller("CN=Me", "CN=Other"));
        Assert.False(Signature.AcceptsInstaller("CN=Me", null));
    }
}
